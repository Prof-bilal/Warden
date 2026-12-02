//go:build linux

package main

import "os"

func platformAgentBackend() string { return "linux" }

func openAgentTTY() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

func defaultExecBin() string {
	return "/.warden/proxy-bridge"
}
