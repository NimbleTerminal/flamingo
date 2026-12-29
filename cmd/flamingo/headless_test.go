// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const smallProfile = "../../testdata/small.json"

func cmd(args ...string) (out, errs string, code int) {
	var o, e bytes.Buffer
	code = command(args[0], args[1:], &o, &e)
	return o.String(), e.String(), code
}

// top prints the table and exits: the options may come before the profile
// or after it.
func TestTopPrintsTheFunctions(t *testing.T) {
	for _, args := range [][]string{
		{"top", "--from", "1ms", "--thread", "main", smallProfile},
		{"top", smallProfile, "--thread=11", "--from=0.001"},
		{"top", "--thread", "main", smallProfile, "--from", "1000µs"},
	} {
		out, errs, code := cmd(args...)
		if code != 0 || errs != "" {
			t.Fatalf("%v: status %d, %q", args, code, errs)
		}
		want := `small.json: 4.00 ms sampled, from 1.00 ms to 41.00 ms of 41.00 ms, on 1 of 2 threads; 0 ns of it is waiting (by name)
        self               total         group                    function
     3.00 ms  75.0%      3.00 ms  75.0%  main                     main.work
     1.00 ms  25.0%      4.00 ms 100.0%  main                     main.main
`
		if out != want {
			t.Errorf("%v printed\n%s\nwant\n%s", args, out, want)
		}
	}
	out, _, code := cmd("top", "--json", "--no-waiting", "--sort", "total", "--limit", "1", smallProfile)
	var got struct {
		Schema    string
		Total     uint64
		Selection struct{ Waiting string }
		Functions []struct {
			Name  string
			Total uint64
		}
		FunctionsInSelection int `json:"functions_in_selection"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 {
		t.Fatalf("top --json: status %d, %v\n%s", code, err, out)
	}
	if got.Schema != "flamingo.top/1" || got.Total != 5_000_000 || got.Selection.Waiting != "left out" || len(got.Functions) != 1 || got.Functions[0].Name != "main.main" || got.FunctionsInSelection != 2 {
		t.Errorf("top --json gave %+v", got)
	}
}

func TestFoldedPrintsTheStacks(t *testing.T) {
	out, errs, code := cmd("folded", smallProfile, "--search", "work")
	if code != 0 || errs != "" || out != "main.main;main.work 4000000\n" {
		t.Errorf("folded --search work: status %d, %q, printed %q", code, errs, out)
	}
	// What it prints, it reads: with no times now, and the same total.
	path := filepath.Join(t.TempDir(), "out.folded")
	all, _, _ := cmd("folded", smallProfile)
	if err := os.WriteFile(path, []byte(all), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errs, code = cmd("top", path, "--limit", "1")
	if code != 0 || !strings.HasPrefix(out, "out.folded: 12000000 of samples (count), which has no times; 7000000 of it is waiting (by name)\n") {
		t.Errorf("top of the folded stacks: status %d, %q, printed\n%s", code, errs, out)
	}
}

// A file or options that cannot be used are one line and status 1, and a
// command line that is not one is the usage and status 2.
func TestTheCommandsRefuseInOneLine(t *testing.T) {
	notes := filepath.Join(t.TempDir(), "notes.json")
	if err := os.WriteFile(notes, []byte(`{"notes": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"top", notes}, 1, "flamingo: notes.json: not a Firefox Profiler profile this program reads: no meta.preprocessedProfileVersion\n"},
		{[]string{"folded", "no-such-file"}, 1, "flamingo: open no-such-file: no such file or directory\n"},
		{[]string{"top", smallProfile, "--thread", "nobody"}, 1, "flamingo: small.json: the options do not fit the profile: the profile has no thread \"nobody\", by id or by name\n"},
		{[]string{"top", smallProfile, "--from", "soon"}, 1, "flamingo: \"soon\" is not a time from the profile's start, such as 1.2s or 1400ms\n"},
		{[]string{"top", smallProfile, "--to", "-1s"}, 1, "flamingo: \"-1s\" is not a time from the profile's start, such as 1.2s or 1400ms\n"},
		{[]string{"top", smallProfile, "--sort", "weight"}, 1, "flamingo: the options do not fit the profile: the order \"weight\" is not self, total or name\n"},
		{[]string{"top", smallProfile, "--limit", "few"}, 1, "flamingo: --limit \"few\" is not a number of rows\n"},
		{[]string{"folded", smallProfile, "--type", "cpu"}, 1, "flamingo: small.json: the options do not fit the profile: the file has times, and one thing its samples are weighed by: there is no sample type to choose\n"},
	} {
		out, errs, code := cmd(tc.args...)
		if code != tc.code || errs != tc.want || out != "" {
			t.Errorf("%v: status %d, printed %q, said %q\nwant status %d and %q", tc.args, code, out, errs, tc.code, tc.want)
		}
	}
	for _, args := range [][]string{{"top"}, {"folded", smallProfile, "another"}, {"top", "--no-such-option", smallProfile}, {"folded", "--json", smallProfile}} {
		if out, errs, code := cmd(args...); code != 2 || out != "" || !strings.Contains(errs, "usage: flamingo "+args[0]) {
			t.Errorf("%v: status %d, printed %q, said %q; want the usage and status 2", args, code, out, errs)
		}
	}
	if ran, _ := headless([]string{smallProfile}); ran {
		t.Error("a profile alone was taken for a command")
	}
	if ran, _ := headless(nil); ran {
		t.Error("no arguments were taken for a command")
	}
}

func TestSaveWritesUnderANameNoFileHas(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, want := range []string{"out.folded", "out-2.folded", "out-3.folded"} {
		got, err := save("out.folded", []byte("main 1\n"))
		if err != nil || got != want {
			t.Fatalf("save wrote %q, %v; want %q", got, err, want)
		}
		if data, _ := os.ReadFile(want); string(data) != "main 1\n" {
			t.Errorf("%s holds %q", want, data)
		}
	}
}

// diff compares two profiles by share: the same profile twice has no
// change, and a range of one against another range of it has.
func TestDiffComparesTwoProfilesByShare(t *testing.T) {
	out, errs, code := cmd("diff", smallProfile, smallProfile, "--limit", "1")
	want := `before  small.json: 12.00 ms sampled, from 0 ns to 41.00 ms of 41.00 ms, on 2 of 2 threads
after   small.json: 12.00 ms sampled, from 0 ns to 41.00 ms of 41.00 ms, on 2 of 2 threads
compared by share of each side's total, not by weight: a change is in points of share, after less before
    self   before → after     total   before → after  group                    function
     0.0      8.3% → 8.3%       0.0    41.7% → 41.7%  main                     main.main
and 2 more functions
`
	if code != 0 || errs != "" || out != want {
		t.Errorf("diff of a profile with itself: status %d, %q, printed\n%s\nwant\n%s", code, errs, out, want)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{"before.folded": "main;work 50\nmain;parse 50\n", "after.folded": "main;work 150\nmain;parse 50\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _, code = cmd("diff", "--json", "--search", "work", filepath.Join(dir, "before.folded"), filepath.Join(dir, "after.folded"))
	if code != 0 || !strings.Contains(out, `"schema": "flamingo.diff/1"`) || !strings.Contains(out, `"search": "work"`) {
		t.Errorf("diff --json: status %d, printed\n%s", code, out)
	}
	out, _, _ = cmd("diff", filepath.Join(dir, "before.folded"), filepath.Join(dir, "after.folded"), "--limit=2")
	if !strings.Contains(out, "+25.0    50.0% → 75.0%") || !strings.Contains(out, "work\n") || !strings.Contains(out, "and 1 more functions") {
		t.Errorf("diff of the two printed\n%s", out)
	}
	for _, args := range [][]string{{"diff", smallProfile}, {"diff"}, {"diff", "a", "b", "c"}} {
		if _, errs, code := cmd(args...); code != 2 || !strings.Contains(errs, "usage: flamingo diff [options] <before> <after>") {
			t.Errorf("%v: status %d, said %q", args, code, errs)
		}
	}
	if _, errs, code := cmd("diff", smallProfile, "no-such-file"); code != 1 || errs != "flamingo: open no-such-file: no such file or directory\n" {
		t.Errorf("diff with a file that is not there: status %d, said %q", code, errs)
	}
}
