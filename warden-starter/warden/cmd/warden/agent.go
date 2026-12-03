package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/warden-sandbox/warden/internal/agentworkspace"
	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
	"github.com/warden-sandbox/warden/internal/sandbox"
)

func cmdAgent(args []string) (int, error) {
	if len(args) > 0 && args[0] == "exec" {
		return cmdAgentExec(args[1:], os.Stdout, os.Stderr)
	}

	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	path := fs.String("policy", "", "policy containing agent.workspace and redaction rules")
	backend := fs.String("backend", "auto", "native projection backend")
	waitForConsole := fs.Duration("wait-for-console", 0, "duration to wait for warden console to attach")
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	wantBackend := platformAgentBackend()
	if *backend != "auto" && *backend != wantBackend {
		return 2, fmt.Errorf("agent projection on %s requires backend %q", runtime.GOOS, wantBackend)
	}
	if *waitForConsole < 0 {
		return 2, fmt.Errorf("--wait-for-console must not be negative")
	}

	p, err := policy.Load(*path)
	if err != nil {
		return 2, err
	}
	if p.Agent == nil {
		return 2, fmt.Errorf("policy must contain agent.workspace and redaction rules")
	}
	absPolicyPath, _ := filepath.Abs(*path)

	cmd, err := p.ResolveCommand(fs.Args())
	if err != nil {
		return 2, err
	}
	return runAgent(p, absPolicyPath, cmd, wantBackend, *waitForConsole)
}

func runAgent(p policy.Policy, absPolicyPath string, cmd []string, wantBackend string, waitForConsole time.Duration) (int, error) {
	var err error
	cmd, err = policy.ResolveExecutable(cmd)
	if err != nil {
		return 2, err
	}
	if err = checkSandboxCommand(cmd); err != nil {
		return 2, err
	}

	session, err := agentworkspace.Prepare(p)
	if err != nil {
		return 1, err
	}
	defer session.Close()
	if sameAgentPath(cmd[0], p.Agent.Workspace) || policy.Within(cmd[0], p.Agent.Workspace) {
		rel, _ := filepath.Rel(p.Agent.Workspace, cmd[0])
		cmd[0] = filepath.Join(session.Dir, rel)
	}

	logFile, _, err := audit.OpenDefault()
	if err != nil {
		return 1, err
	}
	defer logFile.Close()
	logger := audit.New(logFile)
	if err = logger.Log(audit.Event{Type: "agent", Action: "projection", Resource: "workspace", Allowed: true, Reason: "explicit selectors; originals excluded"}); err != nil {
		return 1, err
	}

	var ttyIn io.ReadCloser
	var ttyOut io.Writer
	var ttyReader *bufio.Reader
	defer func() {
		if ttyIn != nil {
			_ = ttyIn.Close()
		}
	}()
	approve := func(prompt, answer string) bool {
		if ttyIn == nil {
			ttyIn, ttyOut, _ = openAgentTTY()
			if ttyIn != nil {
				ttyReader = bufio.NewReader(ttyIn)
			}
		}
		if ttyIn == nil || ttyOut == nil || ttyReader == nil {
			return false
		}
		fmt.Fprintln(ttyOut, prompt)
		line, readErr := ttyReader.ReadString('\n')
		return readErr == nil && strings.TrimSpace(line) == answer
	}

	profiles := map[string]policy.SecretProfile{}
	if len(p.Agent.SecretExec.Profiles) > 0 {
		// Legacy SecretExec requires an interactive controlling terminal before launch.
		if ttyIn == nil {
			var ttyErr error
			ttyIn, ttyOut, ttyErr = openAgentTTY()
			if ttyErr != nil {
				return 1, fmt.Errorf("agent review requires a controlling terminal: %w", ttyErr)
			}
			ttyReader = bufio.NewReader(ttyIn)
		}
		names := make([]string, 0, len(p.Agent.SecretExec.Profiles))
		for name := range p.Agent.SecretExec.Profiles {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			profile := p.Agent.SecretExec.Profiles[name]
			ok := approve(fmt.Sprintf("Allow fixed GET %q using credential %q for this session? Type %q", profile.URL, profile.Env, "allow "+name), "allow "+name)
			if err = logger.Log(audit.Event{Type: "agent", Action: "profile_approval", Resource: name, Allowed: ok}); err != nil {
				return 1, err
			}
			if ok {
				profiles[name] = profile
			}
		}
	}

	needBroker := p.Broker != nil || len(p.Agent.SecretExec.Profiles) > 0
	var srv *broker.Server
	var brokerEndpoint string
	if needBroker {
		extraSecrets := collectRedactionSecrets(p, session)
		if p.Broker != nil && p.Limits.TimeoutS > 0 && brokerHasAskRules(p.Broker) {
			fmt.Fprintf(os.Stderr, "Warden warning: broker policy has interactive ask rules while limits.timeout_s is %ds; consider limits.timeout_s: 0 for interactive sessions.\n", p.Limits.TimeoutS)
		}

		srv, err = broker.Start(broker.Config{
			Broker:         p.Broker,
			Profiles:       profiles,
			ExtraSecrets:   extraSecrets,
			SessionDir:     session.Dir,
			Workspace:      p.Agent.Workspace,
			PolicyPath:     absPolicyPath,
			Logger:         logger,
			WaitForConsole: waitForConsole,
			HasUnappliedChanges: func() (bool, error) {
				changes, cerr := session.Changes()
				if cerr != nil {
					return false, cerr
				}
				return len(changes) > 0, nil
			},
		})
		if err != nil {
			return 1, err
		}
		defer srv.Close()

		brokerEndpoint = srv.Endpoint()
		session.Policy.AgentSocket = brokerEndpoint
	}
	if runtime.GOOS != "linux" {
		execBinHost, err := evalExecutablePath()
		if err != nil {
			return 1, fmt.Errorf("resolve warden executable: %w", err)
		}
		session.Policy.ExecBin = execBinHost
	}
	execBinChild := defaultExecBin()
	if execBinChild == "" {
		return 1, fmt.Errorf("resolve child WARDEN_EXEC_BIN")
	}

	restore := map[string]*string{}
	set := func(name, value string) {
		if _, exists := restore[name]; !exists {
			if old, ok := os.LookupEnv(name); ok {
				v := old
				restore[name] = &v
			} else {
				restore[name] = nil
			}
		}
		_ = os.Setenv(name, value)
	}
	defer func() {
		for k, v := range restore {
			if v == nil {
				_ = os.Unsetenv(k)
			} else {
				_ = os.Setenv(k, *v)
			}
		}
	}()
	for _, name := range p.Agent.Redaction.Env {
		set(name, "__WARDEN_REDACTED_ENV__")
	}
	for _, profile := range p.Agent.SecretExec.Profiles {
		set(profile.Env, "__WARDEN_REDACTED_ENV__")
	}
	if p.Broker != nil {
		for _, recipe := range p.Broker.Recipes {
			if recipe.BearerEnv != "" {
				set(recipe.BearerEnv, "__WARDEN_REDACTED_ENV__")
			}
		}
	}
	set("WARDEN_AGENT_NOTICE", filepath.Join(session.Dir, ".warden", "NOTICE.md"))
	if brokerEndpoint != "" {
		set("WARDEN_AGENT_SOCKET", brokerEndpoint)
	}
	set("WARDEN_EXEC_BIN", execBinChild)

	oldCwd, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if err = os.Chdir(session.Dir); err != nil {
		return 1, err
	}
	defer os.Chdir(oldCwd)
	fmt.Fprintln(os.Stderr, "Warden: declared secrets are hidden. Read .warden/NOTICE.md. Host changes require review after exit.")
	code, err := sandbox.Run(cmd, session.Policy, wantBackend)
	if srv != nil {
		_ = srv.Close()
	}
	if err != nil {
		return code, err
	}
	if code != 0 {
		return code, fmt.Errorf("agent exited unsuccessfully; host files were not changed")
	}
	changes, err := session.Changes()
	if err != nil {
		_ = logger.Log(audit.Event{Type: "agent", Action: "candidate_validation", Resource: "workspace", Allowed: false, Reason: "unsafe projection changes rejected"})
		return 1, err
	}
	if len(changes) == 0 {
		fmt.Fprintln(os.Stderr, "Warden: no workspace changes.")
		return code, nil
	}
	if err = agentworkspace.Review(os.Stderr, changes); err != nil {
		return 1, err
	}
	ok := approve("Apply the reviewed changes, preserving protected values? Type apply (anything else discards).", "apply")
	if err = logger.Log(audit.Event{Type: "agent", Action: "apply_review", Resource: "workspace", Allowed: ok}); err != nil {
		return 1, err
	}
	if !ok {
		fmt.Fprintln(os.Stderr, "Warden: changes discarded.")
		return code, nil
	}
	if err = session.Apply(changes); err != nil {
		_ = logger.Log(audit.Event{Type: "agent", Action: "apply_complete", Resource: "workspace", Allowed: false, Reason: "apply or conflict check failed"})
		return 1, err
	}
	if err = logger.Log(audit.Event{Type: "agent", Action: "apply_complete", Resource: "workspace", Allowed: true}); err != nil {
		return 1, fmt.Errorf("files applied but completion audit failed")
	}
	fmt.Fprintln(os.Stderr, "Warden: reviewed changes applied; protected values preserved.")
	return code, nil
}

func cmdAgentExec(args []string, stdout, stderr io.Writer) (int, error) {
	fs := flag.NewFlagSet("agent exec", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: warden agent exec [--profile NAME | --recipe NAME [--tarball FILE] | --read-file PATH]")
		fmt.Fprintln(stderr, "  --profile string    pre-approved legacy HTTPS GET profile")
		fmt.Fprintln(stderr, "  --recipe string     broker recipe name")
		fmt.Fprintln(stderr, "  --tarball string    tarball path for npm_publish recipe")
		fmt.Fprintln(stderr, "  --read-file string  outside_file alias or canonical path")
	}
	profile := fs.String("profile", "", "pre-approved legacy HTTPS GET profile")
	recipe := fs.String("recipe", "", "broker recipe name")
	tarball := fs.String("tarball", "", "tarball path for npm_publish recipe")
	readFile := fs.String("read-file", "", "outside_file alias or canonical path")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, err
	}
	if fs.NArg() != 0 {
		return 2, fmt.Errorf("agent exec accepts flags only; arbitrary commands never receive secrets")
	}
	modes := 0
	if *profile != "" {
		modes++
	}
	if *recipe != "" {
		modes++
	}
	if *readFile != "" {
		modes++
	}
	if modes != 1 {
		return 2, fmt.Errorf("agent exec requires exactly one of --profile, --recipe, or --read-file")
	}
	if *tarball != "" && *recipe == "" {
		return 2, fmt.Errorf("--tarball requires --recipe")
	}

	socket := os.Getenv("WARDEN_AGENT_SOCKET")
	if socket == "" {
		return 1, fmt.Errorf("agent exec requires a Warden agent session")
	}
	if *profile != "" {
		if err := agentworkspace.RequestProfile(socket, *profile, stdout); err != nil {
			return 1, err
		}
		return 0, nil
	}

	req := broker.ExecuteRequest{Kind: "recipe", Name: *recipe, Tarball: *tarball}
	if *readFile != "" {
		req = broker.ExecuteRequest{Kind: "outside_file", Path: *readFile}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	resp, err := broker.Execute(ctx, socket, req)
	if resp.Stdout != "" {
		_, _ = io.WriteString(stdout, resp.Stdout)
	}
	if *readFile != "" && resp.OutsidePath != "" {
		_, _ = fmt.Fprintln(stdout, resp.OutsidePath)
	}
	if resp.Stderr != "" {
		_, _ = io.WriteString(stderr, resp.Stderr)
	}
	if resp.Error != "" {
		code := resp.ExitCode
		if code == 0 {
			code = 1
		}
		return code, errors.New(resp.Error)
	}
	if err != nil {
		code := resp.ExitCode
		if code == 0 {
			code = 1
		}
		return code, err
	}
	return resp.ExitCode, nil
}

func collectRedactionSecrets(p policy.Policy, s *agentworkspace.Session) []string {
	var out []string
	if p.Agent != nil {
		for _, name := range p.Agent.Redaction.Env {
			if v := os.Getenv(name); v != "" {
				out = append(out, v)
			}
		}
	}
	out = append(out, s.RedactedSecrets()...)
	return out
}

func brokerHasAskRules(b *policy.Broker) bool {
	if b == nil {
		return false
	}
	if b.OutsideFiles.AskArbitrary {
		return true
	}
	for _, r := range b.Recipes {
		if r.Risk == "ask" {
			return true
		}
	}
	return false
}

func evalExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe, nil
	}
	return resolved, nil
}

func sameAgentPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
