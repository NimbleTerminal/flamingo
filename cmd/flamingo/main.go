// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Command flamingo shows a recorded profile in a terminal: every thread over
// time, and one thread's flame chart.
//
//	flamingo [--module path] profile.json
//
// The profile is Firefox Profiler JSON, gzipped or not, as Chronon writes
// with --format gecko. With --module, everything outside that Go module is
// dimmed, until m is pressed.
//
// Built for a browser (GOOS=js GOARCH=wasm) it is the same program in the
// page's terminal, and the profile is one the page hands it (open_js.go).
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	booba "nimbleterminal.dev/booba"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/ui"
)

// version is what -version prints. It is an exploration: there are no
// releases.
const version = "flamingo 0.0.0 (exploration)"

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: flamingo [--module path] <profile.json | profile.json.gz>")
		flag.PrintDefaults()
	}
	showVersion := flag.Bool("version", false, "print the version and exit")
	module := flag.String("module", "", "the Go module `path` that is the program's own: packages outside it are dimmed (m shows them again)")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *module); err != nil {
		fmt.Fprintln(os.Stderr, "flamingo:", err)
		failed(err)
		os.Exit(1)
	}
}

// run reads the profile and builds the program before the screen is taken
// over, so that a file that cannot be shown is one line in the shell.
func run(path, module string) error {
	started := time.Now()
	f, name, err := open(path)
	if err != nil {
		return err
	}
	p, err := ffprofile.Read(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	m, err := ui.New(p, name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer m.Close()
	m.SetModule(module)
	m.Loaded(time.Since(started))
	// booba runs the program in a terminal, or built for a browser in the
	// page's.
	return booba.Run(m)
}
