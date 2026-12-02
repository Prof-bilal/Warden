package broker

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/warden-sandbox/warden/internal/policy"
	"github.com/warden-sandbox/warden/internal/privatefile"
)

const (
	maxTarballCompressedBytes   int64 = 64 << 20
	maxTarballDecompressedBytes int64 = 256 << 20
	maxTarballEntries                 = 10_000
	maxPackageJSONBytes         int64 = 1 << 20
	maxOTPAttempts                    = 3
)

func (s *Server) executeHTTPGet(ctx context.Context, reqID, name string, r policy.Recipe, riskTier string) (int, ExecuteResponse) {
	if r.TimeoutS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(r.TimeoutS)*time.Second)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "invalid recipe URL", RequestID: reqID}
	}
	secret := s.recipeSecrets[name]
	if strings.EqualFold(r.Header, "Authorization") {
		req.Header.Set(r.Header, "Bearer "+secret)
	} else {
		req.Header.Set(r.Header, secret)
	}

	res, err := s.httpClient.Do(req)
	if err != nil {
		return http.StatusBadGateway, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("upstream request failed: %v", err), RequestID: reqID}
	}
	defer res.Body.Close()

	scrubbed, redactions, truncated, err := ReadAndScrub(res.Body, s.allSecrets(), MaxHTTPOutputBytes)
	if err != nil {
		return http.StatusBadGateway, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("read upstream response: %v", err), RequestID: reqID}
	}

	_ = s.logBrokerEvent("execute_complete", "http_get", name, reqID, riskTier, res.StatusCode >= 200 && res.StatusCode < 300, fmt.Sprintf("status=%d redactions=%d truncated=%t", res.StatusCode, redactions, truncated))

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return http.StatusOK, ExecuteResponse{
			ExitCode:  1,
			Stdout:    string(scrubbed),
			Error:     fmt.Sprintf("upstream HTTP %d", res.StatusCode),
			RequestID: reqID,
		}
	}
	return http.StatusOK, ExecuteResponse{
		ExitCode:  0,
		Stdout:    string(scrubbed),
		RequestID: reqID,
	}
}

type npmPackageManifest struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	PublishConfig struct {
		Registry string `json:"registry"`
	} `json:"publishConfig"`
}

func (s *Server) executeNPMPublish(ctx context.Context, promptID int, reqID, name string, r policy.Recipe, tarballArg string) (int, ExecuteResponse) {
	if s.cfg.SessionDir == "" {
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "session directory not configured", RequestID: reqID}
	}
	candidate := tarballArg
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(s.cfg.SessionDir, candidate)
	}
	f, err := OpenRegularNoFollow(candidate)
	if err != nil {
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("invalid tarball path: %v", err), RequestID: reqID}
	}
	canonTar, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		f.Close()
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("resolve tarball path: %v", err), RequestID: reqID}
	}
	canonSession, err := filepath.EvalSymlinks(s.cfg.SessionDir)
	if err != nil {
		f.Close()
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("resolve session directory: %v", err), RequestID: reqID}
	}
	if !policy.Within(canonTar, canonSession) {
		f.Close()
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: "tarball must resolve inside session workspace", RequestID: reqID}
	}

	hostTgz, shaHex, err := copyTarballToHostTemp(f)
	f.Close()
	if err != nil {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}
	defer os.Remove(hostTgz)

	manifest, members, err := inspectNPMPackageTarball(hostTgz)
	if err != nil {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}

	targetRegistry, err := resolveNPMRegistry(manifest.PublishConfig.Registry, r.NetworkAllow)
	if err != nil {
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}

	unapplied := false
	if s.cfg.HasUnappliedChanges != nil {
		unapplied, err = s.cfg.HasUnappliedChanges()
		if err != nil {
			return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("inspect unapplied changes: %v", err), RequestID: reqID}
		}
	}

	if err := s.logBrokerEvent("request_ask", "npm_publish", name, reqID, "ask", true, fmt.Sprintf("%s@%s -> %s", manifest.Name, manifest.Version, targetRegistry)); err != nil {
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID}
	}

	_, err = s.ledger.askApproval(ctx, promptID, reqID, grantKey{}, true, true, OperatorFrame{
		Kind:             "npm_publish",
		Recipe:           name,
		Summary:          fmt.Sprintf("Publish %s@%s to %s", manifest.Name, manifest.Version, targetRegistry),
		Registry:         targetRegistry,
		TarballSHA512:    shaHex,
		TarballFiles:     members,
		UnappliedChanges: unapplied,
	})
	if err != nil {
		return s.mapApprovalError(err, "npm_publish", name, reqID)
	}
	defer s.ledger.finishPrompt(promptID)

	_ = s.logBrokerEvent("request_ask_approved", "npm_publish", name, reqID, "ask", true, targetRegistry)

	out, exitCode, execErr := s.runNPMPublishHost(ctx, promptID, reqID, name, r, hostTgz, targetRegistry)
	scrubbed, redactions, truncated, scrubErr := ReadAndScrub(bytes.NewReader(out), s.allSecrets(), MaxHTTPOutputBytes)
	if scrubErr != nil {
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: scrubErr.Error(), RequestID: reqID}
	}
	_ = s.logBrokerEvent("execute_complete", "npm_publish", name, reqID, "ask", exitCode == 0 && execErr == nil, fmt.Sprintf("exit=%d redactions=%d truncated=%t", exitCode, redactions, truncated))

	if execErr != nil {
		status := http.StatusOK
		if errors.Is(execErr, errConsoleDetached) {
			status = http.StatusServiceUnavailable
		} else if errors.Is(execErr, errApprovalTimeout) {
			status = http.StatusGatewayTimeout
		} else if errors.Is(execErr, errApprovalDenied) {
			status = http.StatusForbidden
		}
		return status, ExecuteResponse{
			ExitCode:  1,
			Stdout:    string(scrubbed),
			Error:     execErr.Error(),
			RequestID: reqID,
		}
	}
	return http.StatusOK, ExecuteResponse{
		ExitCode:  exitCode,
		Stdout:    string(scrubbed),
		RequestID: reqID,
	}
}

func copyTarballToHostTemp(src *os.File) (string, string, error) {
	info, err := src.Stat()
	if err != nil {
		return "", "", fmt.Errorf("stat tarball: %w", err)
	}
	if info.Size() > maxTarballCompressedBytes {
		return "", "", fmt.Errorf("tarball exceeds %d MiB compressed limit", maxTarballCompressedBytes>>20)
	}
	tmp, err := os.CreateTemp("", "warden-npm-tgz-*")
	if err != nil {
		return "", "", fmt.Errorf("create host temp tarball: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := privatefile.Protect(tmpName, false); err != nil {
		tmp.Close()
		return "", "", fmt.Errorf("protect host temp tarball: %w", err)
	}

	h := sha512.New()
	limited := io.LimitReader(src, maxTarballCompressedBytes+1)
	n, err := io.Copy(io.MultiWriter(tmp, h), limited)
	if err != nil {
		tmp.Close()
		return "", "", fmt.Errorf("copy tarball: %w", err)
	}
	if n > maxTarballCompressedBytes {
		tmp.Close()
		return "", "", fmt.Errorf("tarball exceeds %d MiB compressed limit", maxTarballCompressedBytes>>20)
	}
	if err := tmp.Close(); err != nil {
		return "", "", fmt.Errorf("close host temp tarball: %w", err)
	}
	cleanup = false
	return tmpName, hex.EncodeToString(h.Sum(nil)), nil
}

func inspectNPMPackageTarball(hostTgz string) (npmPackageManifest, []string, error) {
	f, err := os.Open(hostTgz)
	if err != nil {
		return npmPackageManifest{}, nil, fmt.Errorf("open host tarball: %w", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return npmPackageManifest{}, nil, fmt.Errorf("invalid gzip tarball: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	seen := make(map[string]struct{})
	var members []string
	var totalDecompressed int64
	var manifestBytes []byte
	manifestFound := false

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return npmPackageManifest{}, nil, fmt.Errorf("read tar entry: %w", err)
		}
		if len(members) >= maxTarballEntries {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball exceeds %d entry limit", maxTarballEntries)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball entry %q uses disallowed link type", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA && hdr.Typeflag != tar.TypeDir {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball entry %q uses disallowed special type %d", hdr.Name, hdr.Typeflag)
		}

		rawName := strings.TrimPrefix(hdr.Name, "./")
		if strings.HasPrefix(rawName, "/") || strings.Contains(rawName, "\\") {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball entry %q uses disallowed absolute or backslash path", hdr.Name)
		}
		clean := path.Clean(rawName)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball entry %q escapes archive root", hdr.Name)
		}
		if clean == "." {
			if hdr.Typeflag != tar.TypeDir {
				return npmPackageManifest{}, nil, fmt.Errorf("invalid non-directory root entry")
			}
			continue
		}
		if _, dup := seen[clean]; dup {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball contains duplicate entry %q", clean)
		}
		seen[clean] = struct{}{}
		members = append(members, clean)

		if hdr.Size < 0 || totalDecompressed+hdr.Size > maxTarballDecompressedBytes {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball exceeds %d MiB decompressed limit", maxTarballDecompressedBytes>>20)
		}
		if clean == "package/package.json" && (hdr.Typeflag == tar.TypeReg || hdr.Typeflag == tar.TypeRegA) {
			if hdr.Size > maxPackageJSONBytes {
				return npmPackageManifest{}, nil, fmt.Errorf("package/package.json exceeds 1 MiB")
			}
			data, err := io.ReadAll(io.LimitReader(tr, maxPackageJSONBytes+1))
			if err != nil {
				return npmPackageManifest{}, nil, fmt.Errorf("read package/package.json: %w", err)
			}
			totalDecompressed += int64(len(data))
			if int64(len(data)) > maxPackageJSONBytes || totalDecompressed > maxTarballDecompressedBytes {
				return npmPackageManifest{}, nil, fmt.Errorf("tarball exceeds decompressed size limit")
			}
			manifestBytes = data
			manifestFound = true
			continue
		}
		n, err := io.Copy(io.Discard, io.LimitReader(tr, maxTarballDecompressedBytes-totalDecompressed+1))
		if err != nil {
			return npmPackageManifest{}, nil, fmt.Errorf("drain tar entry %q: %w", clean, err)
		}
		totalDecompressed += n
		if totalDecompressed > maxTarballDecompressedBytes {
			return npmPackageManifest{}, nil, fmt.Errorf("tarball exceeds %d MiB decompressed limit", maxTarballDecompressedBytes>>20)
		}
	}

	if !manifestFound {
		return npmPackageManifest{}, nil, fmt.Errorf("tarball missing package/package.json")
	}
	var manifest npmPackageManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return npmPackageManifest{}, nil, fmt.Errorf("parse package/package.json: %w", err)
	}
	if manifest.Name == "" || manifest.Version == "" {
		return npmPackageManifest{}, nil, fmt.Errorf("package/package.json must declare name and version")
	}
	return manifest, members, nil
}

func resolveNPMRegistry(pkgRegistry string, allow []string) (string, error) {
	if pkgRegistry != "" {
		norm, err := policy.NormalizeHTTPSRegistryURL(pkgRegistry)
		if err != nil {
			return "", fmt.Errorf("invalid publishConfig.registry: %w", err)
		}
		if !slices.Contains(allow, norm) {
			return "", fmt.Errorf("publishConfig.registry %q is not permitted by recipe.network_allow", norm)
		}
		return norm, nil
	}
	if slices.Contains(allow, policy.DefaultNPMRegistryURL) {
		return policy.DefaultNPMRegistryURL, nil
	}
	if len(allow) == 1 {
		return allow[0], nil
	}
	return "", fmt.Errorf("package.json omits publishConfig.registry and recipe.network_allow has multiple registries")
}

func (s *Server) runNPMPublishHost(ctx context.Context, promptID int, reqID, recipeName string, r policy.Recipe, hostTgz, targetRegistry string) ([]byte, int, error) {
	workDir, err := os.MkdirTemp("", "warden-npm-cwd-*")
	if err != nil {
		return nil, 1, err
	}
	defer os.RemoveAll(workDir)

	homeDir, err := os.MkdirTemp("", "warden-npm-home-*")
	if err != nil {
		return nil, 1, err
	}
	defer os.RemoveAll(homeDir)

	npmrcFile, err := os.CreateTemp(homeDir, ".npmrc-*")
	if err != nil {
		return nil, 1, err
	}
	npmrcPath := npmrcFile.Name()
	defer wipeAndRemoveFile(npmrcPath)

	if err := privatefile.Protect(npmrcPath, false); err != nil {
		npmrcFile.Close()
		return nil, 1, err
	}
	u, err := url.Parse(targetRegistry)
	if err != nil {
		npmrcFile.Close()
		return nil, 1, err
	}
	scopePrefix := "//" + u.Host + strings.TrimRight(u.Path, "/") + "/"
	token := s.recipeSecrets[recipeName]
	content := scopePrefix + ":_authToken=" + token + "\n"
	if _, err := io.WriteString(npmrcFile, content); err != nil {
		npmrcFile.Close()
		return nil, 1, err
	}
	if err := npmrcFile.Sync(); err != nil {
		npmrcFile.Close()
		return nil, 1, err
	}
	if err := npmrcFile.Close(); err != nil {
		return nil, 1, err
	}

	npmBin := s.cfg.NpmBin
	if npmBin == "" {
		npmBin = "npm"
	}

	env := buildCleanHostEnv([]string{"PATH", "SystemRoot"}, s.cfg.NpmExtraEnv)
	env = append(env,
		"HOME="+homeDir,
		"USERPROFILE="+homeDir,
		"NPM_CONFIG_USERCONFIG="+npmrcPath,
		"NPM_CONFIG_GLOBALCONFIG="+npmGlobalNullConfig,
	)

	var otp string
	for attempt := 0; attempt <= maxOTPAttempts; attempt++ {
		args := []string{"publish", hostTgz, "--ignore-scripts", "--registry", targetRegistry}
		if otp != "" {
			args = append(args, "--otp="+otp)
		}
		runCtx := ctx
		var cancel context.CancelFunc
		if r.TimeoutS > 0 {
			runCtx, cancel = context.WithTimeout(ctx, time.Duration(r.TimeoutS)*time.Second)
		}
		cmd := exec.CommandContext(runCtx, npmBin, args...)
		cmd.Dir = workDir
		cmd.Env = env
		out, runErr := cmd.CombinedOutput()
		if cancel != nil {
			cancel()
		}
		if runErr == nil {
			return out, 0, nil
		}
		lower := strings.ToLower(string(out))
		isOTP := strings.Contains(lower, "eotp") || strings.Contains(lower, "one-time pass")
		if !isOTP || attempt >= maxOTPAttempts {
			exitCode := 1
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) && exitErr.ExitCode() != 0 {
				exitCode = exitErr.ExitCode()
			}
			return out, exitCode, nil
		}
		nextOTP, otpErr := s.ledger.requestOTP(ctx, promptID, reqID, recipeName, attempt+1, maxOTPAttempts, "npm requires a 2FA one-time password")
		if otpErr != nil {
			return out, 1, otpErr
		}
		otp = nextOTP
	}
	return nil, 1, fmt.Errorf("exceeded OTP attempts")
}

func wipeAndRemoveFile(path string) {
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		if info, statErr := f.Stat(); statErr == nil && info.Size() > 0 {
			zeros := make([]byte, info.Size())
			_, _ = f.WriteAt(zeros, 0)
			_ = f.Sync()
		}
		_ = f.Close()
	}
	_ = os.Remove(path)
}

func buildCleanHostEnv(keepNames, extra []string) []string {
	parent := os.Environ()
	var out []string
	for _, kv := range parent {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		matched := false
		for _, want := range keepNames {
			if envKeyMatches(k, want) {
				matched = true
				break
			}
		}
		if matched {
			out = append(out, kv)
		}
	}
	out = append(out, extra...)
	return out
}

func (s *Server) executeOutsideFile(ctx context.Context, promptID int, reqID, reqPath string) (int, ExecuteResponse) {
	b := s.cfg.Broker
	targetPath, ok := b.OutsideFiles.Allow[reqPath]
	riskTier := "allow"
	if !ok {
		if !b.OutsideFiles.AskArbitrary || !filepath.IsAbs(reqPath) {
			_ = s.logBrokerEvent("request_deny", "outside_file", reqPath, reqID, "deny", false, "path not allowlisted and ask_arbitrary disabled or relative")
			return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: "outside_file request denied by policy", RequestID: reqID}
		}
		targetPath = reqPath
		riskTier = "ask"
	}

	if b.DenyMatches(reqPath) || b.DenyMatches(targetPath) {
		_ = s.logBrokerEvent("request_deny", "outside_file", targetPath, reqID, "deny", false, "blocked by broker.deny")
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: "outside_file blocked by broker.deny", RequestID: reqID}
	}

	f, err := OpenRegularNoFollow(targetPath)
	if err != nil {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("open outside file: %v", err), RequestID: reqID}
	}
	defer f.Close()

	canon, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("resolve canonical outside path: %v", err), RequestID: reqID}
	}
	if policy.IsProtectedHostPath(canon, s.extraBlockedDirs) || b.DenyMatches(canon) {
		_ = s.logBrokerEvent("request_deny", "outside_file", canon, reqID, "deny", false, "protected host path")
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: "outside_file target is a protected host path", RequestID: reqID}
	}

	info, err := f.Stat()
	if err != nil {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}
	maxBytes := b.OutsideFiles.MaxBytes
	if maxBytes <= 0 {
		maxBytes = policy.DefaultOutsideMaxBytes
	}
	if info.Size() > maxBytes {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("file size %d exceeds max_bytes %d", info.Size(), maxBytes), RequestID: reqID}
	}

	if riskTier == "ask" {
		gKey := grantKey{Kind: "outside_file", Key: canonicalGrantHash(canon)}
		if s.ledger.hasSessionGrant(gKey) {
			riskTier = "session_grant"
			if err := s.logBrokerEvent("request_session_grant", "outside_file", canon, reqID, riskTier, true, "matched session grant"); err != nil {
				return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID}
			}
		} else {
			if err := s.logBrokerEvent("request_ask", "outside_file", canon, reqID, "ask", true, "awaiting console approval"); err != nil {
				return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID}
			}
			res, err := s.ledger.askApproval(ctx, promptID, reqID, gKey, false, false, OperatorFrame{
				Kind:          "outside_file",
				Recipe:        reqPath,
				Summary:       fmt.Sprintf("Read-only snapshot of %s (%d bytes)", canon, info.Size()),
				CanonicalPath: canon,
			})
			if err != nil {
				return s.mapApprovalError(err, "outside_file", canon, reqID)
			}
			action := "request_ask_approved"
			if res.decision == "allow_session" {
				action = "request_session_grant"
			}
			_ = s.logBrokerEvent(action, "outside_file", canon, reqID, "ask", true, canon)
		}
	} else {
		if err := s.logBrokerEvent("request_allow", "outside_file", canon, reqID, "allow", true, "allowlisted alias"); err != nil {
			return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID}
		}
	}

	scrubbed, redactions, truncated, err := ReadAndScrub(f, s.allSecrets(), maxBytes)
	if err != nil {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}
	if truncated {
		return http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("file exceeded max_bytes %d during read", maxBytes), RequestID: reqID}
	}

	finalPath, err := s.publishOutsideSnapshot(reqID, canon, scrubbed)
	if err != nil {
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}

	_ = s.logBrokerEvent("execute_complete", "outside_file", canon, reqID, riskTier, true, fmt.Sprintf("snapshot=%s redactions=%d", finalPath, redactions))
	return http.StatusOK, ExecuteResponse{
		ExitCode:    0,
		OutsidePath: finalPath,
		RequestID:   reqID,
	}
}

func (s *Server) publishOutsideSnapshot(reqID, canon string, data []byte) (string, error) {
	if s.cfg.SessionDir == "" {
		return "", fmt.Errorf("session directory not configured")
	}
	outsideDir := filepath.Join(s.cfg.SessionDir, ".warden", "outside")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		return "", fmt.Errorf("prepare .warden/outside: %w", err)
	}

	maxFiles := s.cfg.Broker.OutsideFiles.MaxSessionFiles
	if maxFiles <= 0 {
		maxFiles = policy.DefaultOutsideMaxSessionFiles
	}
	maxTotal := s.cfg.Broker.OutsideFiles.MaxSessionBytes
	if maxTotal <= 0 {
		maxTotal = policy.DefaultOutsideMaxSessionBytes
	}

	s.outsideMu.Lock()
	defer s.outsideMu.Unlock()
	if s.outsideFiles >= maxFiles {
		return "", fmt.Errorf("outside_files session file quota (%d) exceeded", maxFiles)
	}
	if s.outsideBytes+int64(len(data)) > maxTotal {
		return "", fmt.Errorf("outside_files session byte quota (%d) exceeded", maxTotal)
	}

	sanitized := sanitizeOutsideBasename(filepath.Base(canon))
	finalPath := filepath.Join(outsideDir, reqID+"-"+sanitized)

	tmp, err := os.CreateTemp(outsideDir, ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("create outside snapshot temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := setReadOnlySnapshotPerm(tmpName); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, finalPath); err != nil {
		return "", err
	}
	cleanup = false

	s.outsideFiles++
	s.outsideBytes += int64(len(data))
	return finalPath, nil
}

func sanitizeOutsideBasename(base string) string {
	var b strings.Builder
	for i := 0; i < len(base); i++ {
		c := base[i]
		isOK := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if isOK {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.TrimLeft(b.String(), ".")
	if out == "" {
		return "file"
	}
	return out
}
