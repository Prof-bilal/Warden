//go:build darwin || windows

package main

import (
	"io"
	"os"
	"runtime"
)

func platformAgentBackend() string {
	if runtime.GOOS == "windows" {
		return "windows"
	}
	return "seatbelt"
}

type splitTTYReadCloser struct {
	io.Reader
	closers []io.Closer
}

func (s *splitTTYReadCloser) Close() error {
	var firstErr error
	for _, c := range s.closers {
		if c == nil {
			continue
		}
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func openAgentTTY() (io.ReadCloser, io.Writer, error) {
	if runtime.GOOS == "windows" {
		in, err := os.OpenFile("CONIN$", os.O_RDONLY, 0)
		if err != nil {
			return nil, nil, err
		}
		out, outErr := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
		if outErr != nil {
			return in, os.Stderr, nil
		}
		return &splitTTYReadCloser{Reader: in, closers: []io.Closer{in, out}}, out, nil
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	return f, f, nil
}

func defaultExecBin() string {
	exe, err := evalExecutablePath()
	if err != nil {
		return ""
	}
	return exe
}
