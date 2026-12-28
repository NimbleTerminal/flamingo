// Copyright (c) 2026 Neomantra Corp.
// SPDX-License-Identifier: MIT

// Command slice cuts a small, scrubbed test fixture out of a Firefox
// Profiler JSON file that Chronon wrote: the busiest threads, the first part
// of the capture, only the table rows those samples reach, and nothing of
// the machine it was recorded on.
//
//	go run ./internal/tools/slice -in testdata/local/out.gecko -out testdata/chronon-slice.json
//
// With its defaults, as above, it makes the fixture that is committed.
//
// It prints the number of samples the slice stands for, which the reader's
// test checks.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
)

type obj = map[string]any

func main() {
	in := flag.String("in", "", "the profile to cut from")
	out := flag.String("out", "", "the fixture to write")
	threads := flag.Int("threads", 3, "how many threads to keep, the ones with the most sample rows")
	millis := flag.Float64("ms", 600, "keep the samples of this many milliseconds from the start")
	flag.Parse()
	if err := run(*in, *out, *threads, *millis); err != nil {
		fmt.Fprintln(os.Stderr, "slice:", err)
		os.Exit(1)
	}
}

func run(in, out string, keepThreads int, millis float64) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	var doc obj
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	meta := doc["meta"].(obj)
	capture := meta["chrononCapture"].(obj)
	process := capture["processes"].([]any)[0].(obj)
	intervalNS, err := strconv.ParseFloat(process["labels"].(obj)["chronon.sample_interval_ns"].(string), 64)
	if err != nil {
		return err
	}

	all := doc["threads"].([]any)
	sort.SliceStable(all, func(i, j int) bool { return length(all[i], "samples") > length(all[j], "samples") })
	all = all[:min(keepThreads, len(all))]

	oldStrings := doc["shared"].(obj)["stringArray"].([]any)
	var newStrings []any
	stringAt := map[int]int{}
	str := func(v any) any {
		if v == nil {
			return nil
		}
		old := int(v.(float64))
		if _, ok := stringAt[old]; !ok {
			stringAt[old] = len(newStrings)
			newStrings = append(newStrings, oldStrings[old])
		}
		return stringAt[old]
	}

	total := 0
	threadNames := obj{}
	var kept []any
	for _, t := range all {
		th := t.(obj)
		samples, stacks, frames, funcs := th["samples"].(obj), th["stackTable"].(obj), th["frameTable"].(obj), th["funcTable"].(obj)

		// The samples of the first part of the capture.
		n, at := 0, 0.0
		for _, d := range samples["timeDeltas"].([]any) {
			if at += d.(float64); at > millis {
				break
			}
			n++
		}
		col := func(table obj, name string) []any { return table[name].([]any) }

		// The rows they reach: stacks with their prefixes, then frames, then functions.
		stackAt, frameAt, funcAt := map[int]int{}, map[int]int{}, map[int]int{}
		var newStack, newFrame, newFunc struct{ rows []int }
		var keepStack func(old int) int
		keepStack = func(old int) int {
			if id, ok := stackAt[old]; ok {
				return id
			}
			if p := col(stacks, "prefix")[old]; p != nil {
				keepStack(int(p.(float64))) // a prefix comes before its stack
			}
			stackAt[old] = len(newStack.rows)
			newStack.rows = append(newStack.rows, old)
			return stackAt[old]
		}
		sampleStack := make([]any, n)
		for i := range n {
			if s := col(samples, "stack")[i]; s != nil {
				sampleStack[i] = keepStack(int(s.(float64)))
			}
		}
		for _, old := range newStack.rows {
			f := int(col(stacks, "frame")[old].(float64))
			if _, ok := frameAt[f]; !ok {
				frameAt[f] = len(newFrame.rows)
				newFrame.rows = append(newFrame.rows, f)
			}
		}
		for _, old := range newFrame.rows {
			f := int(col(frames, "func")[old].(float64))
			if _, ok := funcAt[f]; !ok {
				funcAt[f] = len(newFunc.rows)
				newFunc.rows = append(newFunc.rows, f)
			}
		}

		pick := func(table obj, name string, rows []int, remap func(any) any) []any {
			out := make([]any, len(rows))
			for i, old := range rows {
				v := col(table, name)[old]
				if remap != nil {
					v = remap(v)
				}
				out[i] = v
			}
			return out
		}
		index := func(at map[int]int) func(any) any {
			return func(v any) any {
				if v == nil {
					return nil
				}
				return at[int(v.(float64))]
			}
		}
		weights := col(samples, "weight")[:n]
		for _, w := range weights {
			total += int(math.Round(w.(float64) * 1e6 / intervalNS))
		}
		tid := th["tid"]
		tidKey := fmt.Sprint(tid)
		if f, ok := tid.(float64); ok {
			tidKey = strconv.FormatInt(int64(f), 10)
		}
		if name, ok := process["threadNames"].(obj)[tidKey]; ok {
			threadNames[tidKey] = name
		}
		kept = append(kept, obj{
			"name": th["name"], "isMainThread": th["isMainThread"], "pid": th["pid"], "tid": tid,
			"processType": th["processType"], "processName": th["processName"],
			"samples": obj{
				"stack": sampleStack, "timeDeltas": col(samples, "timeDeltas")[:n], "weight": weights,
				"weightType": samples["weightType"], "length": n,
			},
			"stackTable": obj{
				"frame":  pick(stacks, "frame", newStack.rows, index(frameAt)),
				"prefix": pick(stacks, "prefix", newStack.rows, index(stackAt)),
				"length": len(newStack.rows),
			},
			"frameTable": obj{
				"func":   pick(frames, "func", newFrame.rows, index(funcAt)),
				"line":   pick(frames, "line", newFrame.rows, nil),
				"length": len(newFrame.rows),
			},
			"funcTable": obj{
				"name":       pick(funcs, "name", newFunc.rows, str),
				"fileName":   pick(funcs, "fileName", newFunc.rows, str),
				"lineNumber": pick(funcs, "lineNumber", newFunc.rows, nil),
				"length":     len(newFunc.rows),
			},
		})
	}

	slice := obj{
		"meta": obj{
			"interval": meta["interval"], "startTime": 0, "version": meta["version"],
			"preprocessedProfileVersion": meta["preprocessedProfileVersion"],
			"product":                    meta["product"], "importedFrom": meta["importedFrom"],
			"chrononCapture": obj{
				"profilerVersion": capture["profilerVersion"],
				"processes": []any{obj{
					"pid": process["pid"], "host": "host", "user": "user", "commandLine": "gofmt -l src",
					"name": process["name"], "labels": process["labels"], "threadNames": threadNames,
				}},
			},
		},
		"libs": []any{}, "pages": []any{},
		"shared":  obj{"stringArray": newStrings},
		"threads": kept,
	}
	enc, err := json.Marshal(slice)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(enc, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("%d threads, %d bytes, counts sum to %d\n", len(kept), len(enc)+1, total)
	return nil
}

func length(thread any, table string) int {
	return int(thread.(obj)[table].(obj)["length"].(float64))
}
