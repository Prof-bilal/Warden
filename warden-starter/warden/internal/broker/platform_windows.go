//go:build windows

package broker

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
)

const npmGlobalNullConfig = "NUL"

var npmHostEnvKeepNames = []string{"PATH", "SystemRoot", "ComSpec", "PATHEXT", "TEMP", "TMP"}

func listenOperatorEndpoint(l *consoleLedger, meta *SessionMetadata) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen operator TCP socket: %w", err)
	}
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		ln.Close()
		return err
	}
	l.operatorToken = hex.EncodeToString(tokBytes)
	l.listener = ln
	meta.Port = ln.Addr().(*net.TCPAddr).Port
	meta.OperatorToken = l.operatorToken
	return nil
}

func listenSandboxEndpoint(_ string) (net.Listener, string, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", "", err
	}
	raw := make([]byte, 24)
	if _, err = rand.Read(raw); err != nil {
		ln.Close()
		return nil, "", "", err
	}
	sessionToken := hex.EncodeToString(raw)
	endpoint := "tcp://" + ln.Addr().String() + "/" + sessionToken
	return ln, endpoint, sessionToken, nil
}

func envKeyMatches(a, b string) bool {
	return strings.EqualFold(a, b)
}

func setReadOnlySnapshotPerm(path string) error {
	return os.Chmod(path, 0o444)
}
