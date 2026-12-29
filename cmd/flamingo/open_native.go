// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build !js

package main

import (
	"io"
	"os"
	"path/filepath"
)

// open opens the profile at a path, and returns it with the name to show.
// The path - is standard input, which another program is writing folded
// stacks to, say.
func open(path string) (io.ReadCloser, string, error) {
	if path == "-" {
		return io.NopCloser(os.Stdin), "standard input", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	return f, filepath.Base(path), nil
}

// failed tells whoever started the program why it could not run. In a
// terminal the line on standard error has said so.
func failed(error) {}
