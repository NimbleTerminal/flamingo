// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

package formats

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"nimbleterminal.dev/flamingo/internal/ffprofile"
	"nimbleterminal.dev/flamingo/internal/folded"
	"nimbleterminal.dev/flamingo/internal/pprof"
	"nimbleterminal.dev/flamingo/internal/pprof/pproftest"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The format is told from the bytes: gzipped or not, each of the three is
// read by its own reader.
func TestReadTellsTheFormatFromTheBytes(t *testing.T) {
	stacks := []byte("main;work 3\nmain;wait 1\n")
	for _, tc := range []struct {
		name     string
		data     []byte
		timed    bool
		measures int
	}{
		{"Firefox Profiler JSON", fixture(t, "small.json"), true, 0},
		{"JSON after blank lines", append([]byte("\n\n  "), fixture(t, "small.json")...), true, 0},
		{"folded stacks", stacks, false, 1},
		{"folded stacks after a blank line", append([]byte("\n"), stacks...), false, 1},
		{"pprof", pproftest.Small().Encode(), false, 2},
	} {
		for _, gz := range []bool{false, true} {
			data := tc.data
			if gz {
				data = pproftest.Gzip(data)
			}
			p, err := Read(bytes.NewReader(data))
			if err != nil {
				t.Errorf("%s, gzipped %v: %v", tc.name, gz, err)
				continue
			}
			if p.Timed() != tc.timed || len(p.Measures) != tc.measures {
				t.Errorf("%s, gzipped %v: timed %v with %d measures, want %v and %d", tc.name, gz, p.Timed(), len(p.Measures), tc.timed, tc.measures)
			}
		}
	}
}

// A refusal is the reader's whose format the bytes were taken for, and of
// what is none of the three it says so.
func TestReadRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		is   error
		want string
	}{
		{"JSON that is no profile", []byte(`{"notes": 1}`), ffprofile.ErrFormat, "not a Firefox Profiler profile this program reads: no meta.preprocessedProfileVersion"},
		{"folded stacks with a bad line", []byte("main;work 3\nmain;work\n"), folded.ErrFormat, "not folded stacks this program reads: line 2 has no count"},
		{"a pprof cut short", pproftest.Small().Encode()[:40], pprof.ErrFormat, "not a profile this program reads: it is not JSON, its first line is not a folded stack and a count, and it is not a pprof profile this program reads: it is not a protocol buffer"},
		{"prose", []byte("Dear reader,\nthis is not a profile.\n"), ErrFormat, "it is not a pprof profile this program reads: it is text and not a protocol buffer"},
		{"nothing", nil, ErrFormat, "not a profile this program reads: it is empty"},
		{"blank lines", []byte("\n \n"), ErrFormat, "it is empty"},
		{"a bad gzip", []byte("\x1f\x8b\x00\x00"), ErrFormat, "not a profile this program reads: gzip: "},
		{"an empty gzip", pproftest.Gzip(nil), ErrFormat, "it is empty"},
	} {
		_, err := Read(bytes.NewReader(tc.data))
		if !errors.Is(err, tc.is) || !Refused(err) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v\nwant a refusal with %q", tc.name, err, tc.want)
			continue
		}
		if strings.ContainsAny(err.Error(), "\n\x1b") || len(err.Error()) > 300 {
			t.Errorf("%s: the refusal is not one line: %q", tc.name, err)
		}
	}
	if Refused(errors.New("the disk is on fire")) || Refused(nil) {
		t.Error("an error that is no reader's is taken for a refusal")
	}
}

// FuzzRead reads any bytes as a profile of whichever format they look to
// be. It never panics, and what it does not read it refuses in one line.
func FuzzRead(f *testing.F) {
	f.Add(fixture(f, "small.json"))
	f.Add(pproftest.Gzip(fixture(f, "small.json")))
	f.Add([]byte("main;work 3\nmain;wait 1\n"))
	f.Add(pproftest.Small().Encode())
	f.Add(pproftest.Gzip(pproftest.Small().Encode()))
	f.Add([]byte("{"))
	f.Add([]byte(" \n\x1f\x8b"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Read(bytes.NewReader(data))
		if err != nil {
			if !Refused(err) || strings.ContainsAny(err.Error(), "\n\x1b") {
				t.Fatalf("the refusal is %q", err)
			}
			return
		}
		if p.Timed() == (len(p.Measures) > 0) || (!p.Timed() && len(p.Threads) > 0) {
			t.Fatalf("the profile is timed %v with %d measures and %d threads", p.Timed(), len(p.Measures), len(p.Threads))
		}
	})
}
