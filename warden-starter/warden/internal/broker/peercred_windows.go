//go:build windows

package broker

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
)

func operatorConnContext(ctx context.Context, _ net.Conn) context.Context {
	return ctx
}

func verifyOperatorRequest(r *http.Request, expectedToken string) error {
	got := r.Header.Get("X-Warden-Operator-Token")
	if expectedToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(expectedToken)) != 1 {
		return fmt.Errorf("invalid operator token")
	}
	return nil
}
