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
//
// To have two compared, the page leaves both, before and then after,
//
//	globalThis.flamingoProfiles = [{ name, bytes }, { name, bytes }]
//
// and names two on the command line: each call takes the next.
func open(arg string) (io.ReadCloser, string, error) {
	given := js.Global().Get("flamingoProfile")
	if several := js.Global().Get("flamingoProfiles"); several.Type() == js.TypeObject && several.Get("length").Type() == js.TypeNumber && several.Length() > 0 {
		given = several.Call("shift")
		if several.Length() == 0 {
			js.Global().Delete("flamingoProfiles")
		}
	} else {
		// The program has its own copy once it has read it: the page's
		// can go.
		defer js.Global().Delete("flamingoProfile")
	}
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
	return io.NopCloser(bytes.NewReader(buf)), name, nil
}

// headless is the commands that print and exit, which a page has no use
// for.
func headless([]string) (bool, int) { return false, 0 }

// save hands a file to the person as a download from the page: a link to
// the bytes, clicked. Nothing is sent anywhere: the bytes go from the tab
// to the disk.
func save(name string, data []byte) (string, error) {
	document := js.Global().Get("document")
	if document.Type() != js.TypeObject || js.Global().Get("Blob").Type() != js.TypeFunction {
		return "", errors.New("the page has no way to save a file")
	}
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	blob := js.Global().Get("Blob").New([]any{bytes}, map[string]any{"type": "text/plain"})
	url := js.Global().Get("URL").Call("createObjectURL", blob)
	link := document.Call("createElement", "a")
	link.Set("href", url)
	link.Set("download", name)
	link.Call("click")
	js.Global().Get("URL").Call("revokeObjectURL", url)
	return "your downloads, as " + name, nil
}

// failed tells the page why the program could not run.
func failed(err error) {
	if report := js.Global().Get("flamingoFailed"); report.Type() == js.TypeFunction {
		report.Invoke(err.Error())
	}
}
