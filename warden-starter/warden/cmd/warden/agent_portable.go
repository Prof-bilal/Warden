//go:build darwin || windows

package main

import (
	"os"
	"runtime"
)

func platformAgentBackend() string {
	if runtime.GOOS == "windows" {
		return "windows"
	}
	return "seatbelt"
}

func openAgentTTY() (*os.File, error) {
	if runtime.GOOS == "windows" {
		return os.OpenFile("CONIN$", os.O_RDWR, 0)
	}
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

func defaultExecBin() string {
	exe, err := evalExecutablePath()
	if err != nil {
		return ""
	}
	return exe
}
