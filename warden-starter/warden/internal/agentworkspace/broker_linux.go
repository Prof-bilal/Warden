//go:build linux

package agentworkspace

import (
	"io"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
)

// StartBroker exposes only fixed, pre-approved GET operations. No arbitrary
// commands or agent-controlled request bodies receive host credentials.
func StartBroker(dir string, profiles map[string]policy.SecretProfile, logger *audit.Logger) (func(), string, error) {
	srv, err := broker.Start(broker.Config{
		Profiles:   profiles,
		SessionDir: dir,
		Logger:     logger,
	})
	if err != nil {
		return nil, "", err
	}
	return func() { _ = srv.Close() }, srv.Endpoint(), nil
}

// RequestProfile performs a legacy GET /profiles/<name> request.
func RequestProfile(socket, name string, out io.Writer) error {
	return broker.RequestProfile(socket, name, out)
}
