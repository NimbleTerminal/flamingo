// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build !js

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"nimbleterminal.dev/flamingo/internal/formats"
	"nimbleterminal.dev/flamingo/internal/report"
)

// The commands that print and exit, and never take over the screen:
//
//	flamingo top [--json] [options] <profile | ->
//	flamingo folded [options] <profile | ->
//	flamingo diff [--json] [options] <before> <after>
//
// with the options --from and --to, a range of time from the profile's
// start; --thread, a thread by its id or name, which may be given more than
// once; --search, to keep what has a matching function on its stack;
// --no-waiting; and for a pprof profile --type, one of its sample types.
// They add up what the merged screens add up, by the same code.

// headless runs one of those commands if the arguments name one, and
// returns the status to exit with.
func headless(args []string) (ran bool, code int) {
	if len(args) == 0 || (args[0] != "top" && args[0] != "folded" && args[0] != "diff") {
		return false, 0
	}
	return true, command(args[0], args[1:], os.Stdout, os.Stderr)
}

// list is an option that may be given more than once.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// clock reads a time from the profile's start: a length of time as Go
// writes one, 1.2s or 1400ms, or a number of seconds.
func clock(s string) (uint64, error) {
	if seconds, err := strconv.ParseFloat(s, 64); err == nil {
		s = strconv.FormatFloat(seconds, 'f', -1, 64) + "s"
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%q is not a time from the profile's start, such as 1.2s or 1400ms", s)
	}
	return uint64(d), nil
}

// command runs top or folded, printing to out and saying what went wrong
// on errs. The status is 0, 1 for a file or options that cannot be used,
// or 2 for a command line that is not one.
func command(name string, args []string, out, errs io.Writer) int {
	fs := flag.NewFlagSet("flamingo "+name, flag.ContinueOnError)
	fs.SetOutput(errs)
	var (
		o        report.Options
		threads  list
		from, to string
		asJSON   bool
		order    = report.BySelf
		rows     string
	)
	fs.StringVar(&from, "from", "", "the start of the range, a `time` from the profile's start: 1.2s, 1400ms, or seconds as a number")
	fs.StringVar(&to, "to", "", "the end of the range, a `time` from the profile's start")
	fs.Var(&threads, "thread", "a thread, by its `id or name`; give it again for another (default: every thread)")
	fs.StringVar(&o.Search, "search", "", "keep only what has a function whose name contains this `text` on its stack")
	fs.BoolVar(&o.NoWaiting, "no-waiting", false, "leave out what ends in a function a parked thread sits in (a guess from its name)")
	fs.StringVar(&o.Type, "type", "", "of a pprof profile, the sample type by its `name` (default: the one the file shows first)")
	want := "<profile | ->"
	switch name {
	case "top":
		fs.BoolVar(&asJSON, "json", false, "print JSON (schema "+report.TopSchema+"), with every row unless --limit is given")
		fs.StringVar(&order, "sort", report.BySelf, "the order: self, total or name")
		fs.StringVar(&rows, "limit", "", "the most rows to print, a `number`, or 0 for all (default: 30, or all with --json)")
	case "diff":
		want, order = "<before> <after>", report.ByChange
		fs.BoolVar(&asJSON, "json", false, "print JSON (schema "+report.DiffSchema+"), with every row unless --limit is given")
		fs.StringVar(&order, "sort", report.ByChange, "the order: change or total-change, the largest first whichever way, or self, total or name")
		fs.StringVar(&rows, "limit", "", "the most rows to print, a `number`, or 0 for all (default: 30, or all with --json)")
	}
	fs.Usage = func() {
		fmt.Fprintf(errs, "usage: flamingo %s [options] %s\n", name, want)
		if name == "diff" {
			fmt.Fprintln(errs, "  the options are applied to both profiles, which are compared by share and not by weight")
		}
		fs.PrintDefaults()
	}
	// The options may come before the profile or after it.
	var files []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		files, rest = append(files, fs.Arg(0)), fs.Args()[1:]
	}
	if (name == "diff" && len(files) != 2) || (name != "diff" && len(files) != 1) {
		fs.Usage()
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(errs, "flamingo:", err)
		return 1
	}
	var err error
	if from != "" {
		if o.From, err = clock(from); err != nil {
			return fail(err)
		}
		o.HasFrom = true
	}
	if to != "" {
		if o.To, err = clock(to); err != nil {
			return fail(err)
		}
		o.HasTo = true
	}
	o.Threads = threads

	// read reads a profile and adds up what the options select of it.
	read := func(path string) (*report.Added, string, error) {
		f, shown, err := open(path)
		if err != nil {
			return nil, "", err
		}
		p, err := formats.Read(f)
		f.Close()
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", shown, err)
		}
		added, err := report.Add(p, o)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", shown, err)
		}
		return added, shown, nil
	}
	added, shown, err := read(files[0])
	if err != nil {
		return fail(err)
	}
	limit := 30
	if asJSON {
		limit = 0
	}
	if rows != "" {
		if limit, err = strconv.Atoi(rows); err != nil || limit < 0 {
			return fail(fmt.Errorf("--limit %q is not a number of rows", rows))
		}
	}
	if name == "diff" {
		after, afterShown, err := read(files[1])
		if err != nil {
			return fail(err)
		}
		d, err := report.NewDiff(added, after, shown, afterShown, order, limit)
		if err != nil {
			return fail(err)
		}
		if asJSON {
			err = d.WriteJSON(out)
		} else {
			err = d.WriteText(out)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}
	if name == "folded" {
		if _, err := added.WriteFolded(out); err != nil {
			return fail(err)
		}
		return 0
	}
	top, err := report.NewTop(added, shown, order, limit)
	if err != nil {
		return fail(err)
	}
	if asJSON {
		err = top.WriteJSON(out)
	} else {
		err = top.WriteText(out)
	}
	if err != nil {
		return fail(err)
	}
	return 0
}
