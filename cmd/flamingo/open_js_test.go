// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build js

package main

import (
	"errors"
	"io"
	"syscall/js"
	"testing"
)

func give(name any, data []byte) {
	array := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(array, data)
	profile := js.Global().Get("Object").New()
	profile.Set("name", name)
	profile.Set("bytes", array)
	js.Global().Set("flamingoProfile", profile)
}

func TestOpenReadsTheProfileThePageLeft(t *testing.T) {
	give("capture.json", []byte(`{"meta": 1}`))
	f, name, err := open("argument")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	if string(got) != `{"meta": 1}` || name != "capture.json" {
		t.Errorf("open gave %q named %q, want the page's bytes and name", got, name)
	}
	if left := js.Global().Get("flamingoProfile"); !left.IsUndefined() {
		t.Error("the page's copy of the profile was not let go")
	}
	// With no name from the page, the argument is the name.
	give(js.Undefined(), []byte("x"))
	if _, name, err := open("argument"); err != nil || name != "argument" {
		t.Errorf("with no name from the page: %q, %v; want the argument", name, err)
	}
}

func TestOpenWithNoProfileSaysSo(t *testing.T) {
	js.Global().Delete("flamingoProfile")
	if _, _, err := open("x"); !errors.Is(err, errNoProfile) {
		t.Errorf("open with nothing left: %v, want errNoProfile", err)
	}
	// Something that is not bytes is no profile either.
	bad := js.Global().Get("Object").New()
	bad.Set("name", "x")
	bad.Set("bytes", "not bytes")
	js.Global().Set("flamingoProfile", bad)
	if _, _, err := open("x"); !errors.Is(err, errNoProfile) {
		t.Errorf("open of a profile whose bytes are a string: %v, want errNoProfile", err)
	}
	js.Global().Delete("flamingoProfile")
}

func TestFailedTellsThePage(t *testing.T) {
	var told string
	report := js.FuncOf(func(_ js.Value, args []js.Value) any {
		told = args[0].String()
		return nil
	})
	defer report.Release()
	js.Global().Set("flamingoFailed", report)
	defer js.Global().Delete("flamingoFailed")
	failed(errors.New("no samples"))
	if told != "no samples" {
		t.Errorf("the page was told %q, want the error", told)
	}
	js.Global().Delete("flamingoFailed")
	failed(errors.New("nobody is listening")) // and does not panic
}

// Two profiles left for the program, to be compared, are taken in order,
// and the page's copies let go.
func TestOpenTakesTwoProfilesInOrder(t *testing.T) {
	js.Global().Delete("flamingoProfile")
	list := js.Global().Get("Array").New()
	for _, name := range []string{"before.folded", "after.folded"} {
		data := js.Global().Get("Uint8Array").New(len(name))
		js.CopyBytesToJS(data, []byte(name))
		entry := js.Global().Get("Object").New()
		entry.Set("name", name)
		entry.Set("bytes", data)
		list.Call("push", entry)
	}
	js.Global().Set("flamingoProfiles", list)
	for _, want := range []string{"before.folded", "after.folded"} {
		r, name, err := open("argument")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(r)
		if name != want || string(got) != want {
			t.Errorf("open gave %q holding %q, want %q", name, got, want)
		}
	}
	if left := js.Global().Get("flamingoProfiles"); !left.IsUndefined() {
		t.Error("the page's two profiles are still there after both were taken")
	}
	if _, _, err := open("argument"); err == nil {
		t.Error("a third profile was opened")
	}
}
