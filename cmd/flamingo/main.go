// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Command flamingo shows a recorded profile in a terminal: every thread over
// time, one thread's flame chart, and the time of any stretch added up.
//
//	flamingo [--module path] profile
//	perf script | inferno-collapse-perf | flamingo -
//
// The profile is Firefox Profiler JSON, as Chronon writes with --format
// gecko; pprof, as Go writes; or folded stacks, a stack and a count to a
// line. Any of them may be gzipped, and which it is is told from its bytes.
// The last two say nothing of when, so of them there is only the adding
// up. A profile named - is read from standard input. With --module,
// everything outside that Go module is dimmed, until m is pressed.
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

	"nimbleterminal.dev/flamingo/internal/formats"
	"nimbleterminal.dev/flamingo/internal/ui"
)

// version is what -version prints. It is an exploration: there are no
// releases.
const version = "flamingo 0.0.0 (exploration)"

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: flamingo [--module path] <profile | ->")
		fmt.Fprintln(flag.CommandLine.Output(), "       flamingo top [--json] [options] <profile | ->     the functions, printed")
		fmt.Fprintln(flag.CommandLine.Output(), "       flamingo folded [options] <profile | ->          folded stacks, printed")
		fmt.Fprintln(flag.CommandLine.Output(), "  a profile is Firefox Profiler JSON, pprof or folded stacks, gzipped or not; - is standard input")
		flag.PrintDefaults()
	}
	if ran, code := headless(os.Args[1:]); ran {
		os.Exit(code)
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
	p, err := formats.Read(f)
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
	m.SetSave(save)
	m.Loaded(time.Since(started))
	// booba runs the program in a terminal, or built for a browser in the
	// page's.
	return booba.Run(m)
}
