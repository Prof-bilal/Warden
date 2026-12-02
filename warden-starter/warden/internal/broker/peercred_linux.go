//go:build linux

package broker

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"

	"golang.org/x/sys/unix"
)

type unixConnContextKey struct{}

func operatorConnContext(ctx context.Context, c net.Conn) context.Context {
	if uc, ok := c.(*net.UnixConn); ok {
		return context.WithValue(ctx, unixConnContextKey{}, uc)
	}
	return ctx
}

func verifyOperatorRequest(r *http.Request, _ string) error {
	uc, ok := r.Context().Value(unixConnContextKey{}).(*net.UnixConn)
	if !ok || uc == nil {
		return fmt.Errorf("missing Unix peer connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return fmt.Errorf("inspect Unix peer connection: %w", err)
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return fmt.Errorf("control Unix peer connection: %w", err)
	}
	if credErr != nil {
		return fmt.Errorf("read SO_PEERCRED: %w", credErr)
	}
	if int(cred.Uid) != os.Getuid() {
		return fmt.Errorf("operator peer UID %d does not match supervisor UID %d", cred.Uid, os.Getuid())
	}
	return nil
}
