//go:build linux

package main

import (
	"io"
	"os"
)

func platformAgentBackend() string { return "linux" }

func openAgentTTY() (io.ReadCloser, io.Writer, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	return f, f, nil
}

func defaultExecBin() string {
	return "/.warden/proxy-bridge"
}
