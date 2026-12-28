// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build js

package main

import (
	"bytes"
	"errors"
	"io"
	"syscall/js"
)

// In a browser there are no files to open. The page reads the profile, one
// the person chose from their disk or the page's own sample, and leaves it
// for the program before starting it:
//
//	globalThis.flamingoProfile = { name: "profile.json", bytes: Uint8Array }
//
// and it may define flamingoFailed(message) to be told why the program
// could not run. Nothing is sent anywhere: the bytes are the tab's own.

// errNoProfile is what open returns when the page left no profile.
var errNoProfile = errors.New("the page gave no profile: it sets flamingoProfile to { name, bytes } before it starts the program")

// open returns the profile the page left, and the name to show for it: the
// page's, or the argument when the page gave none.
func open(arg string) (io.ReadCloser, string, error) {
	given := js.Global().Get("flamingoProfile")
	if given.Type() != js.TypeObject {
		return nil, "", errNoProfile
	}
	data := given.Get("bytes")
	if data.Type() != js.TypeObject || !data.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, "", errNoProfile
	}
	buf := make([]byte, data.Get("byteLength").Int())
	js.CopyBytesToGo(buf, data)
	name := arg
	if n := given.Get("name"); n.Type() == js.TypeString && n.String() != "" {
		name = n.String()
	}
	// The program has its own copy now: the page's can go.
	js.Global().Delete("flamingoProfile")
	return io.NopCloser(bytes.NewReader(buf)), name, nil
}

// failed tells the page why the program could not run.
func failed(err error) {
	if report := js.Global().Get("flamingoFailed"); report.Type() == js.TypeFunction {
		report.Invoke(err.Error())
	}
}
