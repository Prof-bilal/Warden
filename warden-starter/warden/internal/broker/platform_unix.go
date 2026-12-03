//go:build unix

package broker

import (
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/warden-sandbox/warden/internal/privatefile"
)

const npmGlobalNullConfig = "/dev/null"

var npmHostEnvKeepNames = []string{"PATH"}

func listenOperatorEndpoint(l *consoleLedger, meta *SessionMetadata) error {
	sockPath := filepath.Join(l.sessionsDir, l.sessionID+".sock")
	if len(sockPath) > maxUnixSunPathLen {
		return fmt.Errorf("operator socket path %q exceeds %d-byte sun_path limit; set XDG_STATE_HOME to a shorter path", sockPath, maxUnixSunPathLen)
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return fmt.Errorf("listen operator Unix socket: %w", err)
	}
	if err := privatefile.Protect(sockPath, false); err != nil {
		ln.Close()
		_ = os.Remove(sockPath)
		return fmt.Errorf("protect operator Unix socket: %w", err)
	}
	l.sockPath = sockPath
	l.listener = ln
	return nil
}

func listenSandboxEndpoint(sessionDir string) (net.Listener, string, string, error) {
	if sessionDir == "" {
		return nil, "", "", fmt.Errorf("broker requires SessionDir on Unix")
	}
	sockDir := filepath.Join(sessionDir, ".warden")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		return nil, "", "", err
	}
	sockPath := filepath.Join(sockDir, "broker.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, "", "", err
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		ln.Close()
		return nil, "", "", err
	}
	return ln, sockPath, "", nil
}

func envKeyMatches(a, b string) bool {
	return a == b
}

func setReadOnlySnapshotPerm(path string) error {
	return os.Chmod(path, 0o444)
}
