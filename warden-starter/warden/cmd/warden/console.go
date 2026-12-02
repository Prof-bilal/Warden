package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
)

var (
	ansiCSIPattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	ansiOSCPattern = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)?`)
	consoleOTPRule = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z-]{5,15}$`)
)

type consoleSession struct {
	meta     broker.SessionMetadata
	metaPath string
	sockPath string
}

func cmdConsole(args []string) int {
	fs := flag.NewFlagSet("console", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	sessionID := fs.String("session", "", "session ID to attach to")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "warden console: unexpected positional arguments")
		return 2
	}

	stateDir, err := audit.StateDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warden console: %v\n", err)
		return 1
	}

	sessions, err := discoverConsoleSessions(stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warden console: %v\n", err)
		return 1
	}
	if len(sessions) == 0 {
		fmt.Fprintln(os.Stderr, "warden console: no active brokered agent sessions found")
		return 1
	}

	var chosen *consoleSession
	if *sessionID == "" {
		if len(sessions) > 1 {
			fmt.Fprintln(os.Stderr, "warden console: multiple active sessions; pass --session <id>:")
			for _, s := range sessions {
				fmt.Fprintf(os.Stderr, "  %s  pid=%d  workspace=%s\n", sanitizeTerminalText(s.meta.SessionID), s.meta.PID, sanitizeTerminalText(s.meta.Workspace))
			}
			return 1
		}
		chosen = &sessions[0]
	} else {
		for i := range sessions {
			if sessions[i].meta.SessionID == *sessionID {
				chosen = &sessions[i]
				break
			}
		}
		if chosen == nil {
			fmt.Fprintf(os.Stderr, "warden console: session %q not found\n", *sessionID)
			return 1
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runConsoleSession(ctx, *chosen, os.Stdin, os.Stdout, os.Stderr); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(os.Stderr, "warden console: %v\n", err)
		return 1
	}
	return 0
}

func discoverConsoleSessions(stateDir string) ([]consoleSession, error) {
	sessionsDir := filepath.Join(stateDir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var active []consoleSession
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		metaPath := filepath.Join(sessionsDir, entry.Name())
		baseID := strings.TrimSuffix(entry.Name(), ".json")
		sockPath := filepath.Join(sessionsDir, baseID+".sock")

		raw, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var meta broker.SessionMetadata
		if err := json.Unmarshal(raw, &meta); err != nil {
			_ = os.Remove(metaPath)
			_ = os.Remove(sockPath)
			continue
		}

		if !probeConsoleEndpoint(meta, sockPath) {
			if meta.SessionID != baseID || !isProcessAlive(meta.PID) {
				_ = os.Remove(metaPath)
				_ = os.Remove(sockPath)
				continue
			}
		}

		active = append(active, consoleSession{
			meta:     meta,
			metaPath: metaPath,
			sockPath: sockPath,
		})
	}

	sort.Slice(active, func(i, j int) bool {
		if active[i].meta.StartedAt != active[j].meta.StartedAt {
			return active[i].meta.StartedAt < active[j].meta.StartedAt
		}
		return active[i].meta.SessionID < active[j].meta.SessionID
	})
	return active, nil
}

func probeConsoleEndpoint(meta broker.SessionMetadata, sockPath string) bool {
	network := "unix"
	addr := sockPath
	if meta.Port > 0 {
		network = "tcp"
		addr = fmt.Sprintf("127.0.0.1:%d", meta.Port)
	}
	conn, err := net.DialTimeout(network, addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func runConsoleSession(ctx context.Context, sess consoleSession, in io.Reader, out, errOut io.Writer) error {
	network := "unix"
	addr := sess.sockPath
	if sess.meta.Port > 0 {
		network = "tcp"
		addr = fmt.Sprintf("127.0.0.1:%d", sess.meta.Port)
	}

	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(dctx, network, addr)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://operator/operator/v1/stream", nil)
	if err != nil {
		return err
	}
	if sess.meta.OperatorToken != "" {
		req.Header.Set("X-Warden-Operator-Token", sess.meta.OperatorToken)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("stream rejected (HTTP %d): %s", res.StatusCode, sanitizeTerminalText(string(body)))
	}

	fmt.Fprintf(out, "Attached to Warden session %s (workspace: %s)\n", sanitizeTerminalText(sess.meta.SessionID), sanitizeTerminalText(sess.meta.Workspace))
	fmt.Fprintln(out, "Commands: <id> y (allow once), <id> s (session grant), <id> n [reason] (deny), <id> otp <code>")

	streamErrCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(res.Body)
		scanner.Buffer(make([]byte, 4096), 1024*1024)
		for scanner.Scan() {
			var frame broker.OperatorFrame
			if err := json.Unmarshal(scanner.Bytes(), &frame); err != nil {
				continue
			}
			renderOperatorFrame(out, frame)
		}
		streamErrCh <- scanner.Err()
	}()

	inputLines := make(chan string)
	go func() {
		defer close(inputLines)
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			inputLines <- scanner.Text()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case sErr := <-streamErrCh:
			if sErr != nil && !errors.Is(sErr, io.ErrUnexpectedEOF) {
				return sErr
			}
			fmt.Fprintln(out, "Session stream closed.")
			return nil
		case line, ok := <-inputLines:
			if !ok {
				return nil
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			dec, err := parseOperatorCommand(line)
			if err != nil {
				fmt.Fprintf(errOut, "Invalid input: %v\n", err)
				continue
			}
			if err := postOperatorDecision(ctx, client, sess.meta.OperatorToken, dec); err != nil {
				fmt.Fprintf(errOut, "Decision failed: %v\n", err)
			}
		}
	}
}

func postOperatorDecision(ctx context.Context, client *http.Client, token string, dec broker.OperatorDecision) error {
	raw, err := json.Marshal(dec)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://operator/operator/v1/decide", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Warden-Operator-Token", token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("HTTP %d: %s", res.StatusCode, sanitizeTerminalText(string(body)))
	}
	return nil
}

func renderOperatorFrame(w io.Writer, f broker.OperatorFrame) {
	switch f.Type {
	case "prompt":
		fmt.Fprintf(w, "\n[%d] (%s) recipe=%s summary=%s\n", f.PromptID, sanitizeTerminalText(f.Kind), sanitizeTerminalText(f.Recipe), sanitizeTerminalText(f.Summary))
		if f.Registry != "" {
			fmt.Fprintf(w, "    registry: %s\n", sanitizeTerminalText(f.Registry))
		}
		if f.TarballSHA512 != "" {
			fmt.Fprintf(w, "    tarball sha512: %s\n", sanitizeTerminalText(f.TarballSHA512))
		}
		if len(f.TarballFiles) > 0 {
			fmt.Fprintf(w, "    files (%d):\n", len(f.TarballFiles))
			for _, m := range f.TarballFiles {
				fmt.Fprintf(w, "      - %s\n", sanitizeTerminalText(m))
			}
		}
		if f.UnappliedChanges {
			fmt.Fprintln(w, "    WARNING: projection has unapplied workspace edits")
		}
		if f.CanonicalPath != "" {
			fmt.Fprintf(w, "    canonical path (read-only snapshot): %s\n", sanitizeTerminalText(f.CanonicalPath))
		}
		if f.ExpiresAt != "" {
			fmt.Fprintf(w, "    expires: %s\n", sanitizeTerminalText(f.ExpiresAt))
		}
		fmt.Fprintf(w, "    Enter: %d y | %d s | %d n [reason]\n", f.PromptID, f.PromptID, f.PromptID)
	case "otp_prompt":
		fmt.Fprintf(w, "\n[%d] OTP challenge (%d/%d) for %s: %s\n", f.PromptID, f.Attempt, f.MaxAttempts, sanitizeTerminalText(f.Recipe), sanitizeTerminalText(f.Message))
		fmt.Fprintf(w, "    Enter: %d otp <code> | %d n [reason]\n", f.PromptID, f.PromptID)
	case "cancelled":
		fmt.Fprintf(w, "[%d] Cancelled: %s\n", f.PromptID, sanitizeTerminalText(f.Reason))
	case "expired":
		fmt.Fprintf(w, "[%d] Expired\n", f.PromptID)
	}
}

func parseOperatorCommand(line string) (broker.OperatorDecision, error) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) < 2 {
		return broker.OperatorDecision{}, fmt.Errorf("expected '<id> y|s|n [reason]|otp <code>'")
	}
	id, err := strconv.Atoi(fields[0])
	if err != nil || id <= 0 {
		return broker.OperatorDecision{}, fmt.Errorf("request ID %q must be a positive integer", fields[0])
	}
	cmd := strings.ToLower(fields[1])
	switch cmd {
	case "y":
		if len(fields) != 2 {
			return broker.OperatorDecision{}, fmt.Errorf("unexpected arguments after '%d y'", id)
		}
		return broker.OperatorDecision{PromptID: id, Decision: "allow_once"}, nil
	case "s":
		if len(fields) != 2 {
			return broker.OperatorDecision{}, fmt.Errorf("unexpected arguments after '%d s'", id)
		}
		return broker.OperatorDecision{PromptID: id, Decision: "allow_session"}, nil
	case "n":
		reason := strings.Join(fields[2:], " ")
		return broker.OperatorDecision{PromptID: id, Decision: "deny", Reason: reason}, nil
	case "otp":
		if len(fields) != 3 {
			return broker.OperatorDecision{}, fmt.Errorf("expected '%d otp <code>'", id)
		}
		if !consoleOTPRule.MatchString(fields[2]) {
			return broker.OperatorDecision{}, fmt.Errorf("OTP code must match ^[0-9A-Za-z-]{6,16}$")
		}
		return broker.OperatorDecision{PromptID: id, Decision: "otp", OTP: fields[2]}, nil
	default:
		return broker.OperatorDecision{}, fmt.Errorf("unknown action %q (want y, s, n, or otp)", fields[1])
	}
}

func sanitizeTerminalText(s string) string {
	s = ansiCSIPattern.ReplaceAllString(s, "")
	s = ansiOSCPattern.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
