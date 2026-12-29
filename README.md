# flamingo — A profile viewer for terminals & browsers, drawn on the GPU

<p>
    <a href="https://pkg.go.dev/nimbleterminal.dev/flamingo"><img src="https://pkg.go.dev/badge/nimbleterminal.dev/flamingo.svg" alt="Go Reference"></a>
    <a href="https://github.com/NimbleTerminal/flamingo/actions/workflows/ci.yml"><img src="https://github.com/NimbleTerminal/flamingo/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
    <a href="./LICENSE.txt"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
    <a href="./CODE_OF_CONDUCT.md"><img src="https://img.shields.io/badge/Contributor%20Covenant-2.1-4baaaa.svg" alt="Code Of Conduct"></a>
</p>

Open a recorded profile and see, by looking and moving around, which threads
were busy when and what one of them was doing. `flamingo`
(`nimbleterminal.dev/flamingo`) draws with
[ntspanmap](https://github.com/NimbleTerminal/ntspanmap), a GPU span-map
engine, and is the same program in a terminal and, built for
`GOOS=js GOARCH=wasm`, in a browser tab.

- **The overview** has a row for each thread, the busiest first, and time
  across. A row is coloured by what the thread was in: a Go function's
  package, or for other code the file it is from.
- **A thread's flame chart** has a row for each depth of the stack, the root
  at the top. A box is one function for as long as it stays on the stack,
  with its name where it fits.
- **A selection** that the keys move: a thread on the overview, a box on a
  flame chart.
- **The time added up**, of a range of time and of the threads you mark on
  those two: a flame graph of the stacks merged by function, a table of the
  functions with their own time and their total, and one function's callers
  and callees. Other viewers add up the whole file; here it is the stretch
  you are looking at.
- **Two profiles compared**, by each function's share of its own profile:
  a table of what changed, and the merged graph of one side coloured by the
  change.
- **A search** by function name dims everything else, and says how many
  functions match and what share of the time they are on the stack for.

It reads Firefox Profiler JSON, which
[Chronon](https://github.com/hudson-trading/chronon) writes, and with times
in it has every screen. It also reads pprof, which Go writes, and folded
stacks, which say how much and not when: of those it has the adding up. It
is an exploration: small, and expected to change.

[**Try it in your browser →**](https://nimbleterminal.github.io/flamingo/) · [Guide](./GUIDE.md) · [`top --json`](./docs/top-json.md) · [Changelog](./CHANGELOG.md) · [Architecture & Invariants](./AGENTS.md)

<p>
  <a href="https://nimbleterminal.github.io/flamingo/"><img src="docs/media/demo.gif" alt="flamingo in a terminal on three threads of gofmt: the overview, every group's colour, the overview without waiting, one thread's flame chart with names in its boxes, zoomed, searched for printer, and back; then a range of time marked and added up as a merged flame graph, without waiting, as a table of functions, and as one function's callers and callees" width="840"></a>
</p>

The recording is flamingo in a terminal on its sample, three threads of
`gofmt` over 600 ms cut from a real capture.

## Install

flamingo uses ntspanmap from a checkout beside it, until ntspanmap has a
release to require. Clone both into one directory and build:

```sh
git clone https://github.com/NimbleTerminal/ntspanmap
git clone https://github.com/NimbleTerminal/flamingo
cd flamingo
task build        # or: go build -o flamingo ./cmd/flamingo
```

It needs Go 1.27 and a GPU. For a sharp picture the terminal needs the Kitty
graphics protocol ([Ghostty](https://ghostty.org),
[Kitty](https://sw.kovidgoyal.net/kitty/)); elsewhere the picture is drawn in
half blocks.

## Status

Version 0.1.0 is not released, and everything may change.

- **Three inputs**, gzipped or not, told apart by their bytes. Firefox
  Profiler "processed profile" JSON, version 57: only Chronon's output has
  been tried. pprof: tried on the heap and CPU profiles Go's runtime writes.
  Folded stacks, a stack and a count to a line. A file that is none of
  them, or of a version or shape not known, is refused with a line that
  says what was found.
- **Where it has been run.** Under a terminal recorder, and in a headless
  Chrome with WebGPU. It has not yet been tried by hand in a terminal
  window, nor in Safari or Edge.
- **Waiting is a guess** unless the profile measured it. See
  [Known limitations](#known-limitations).

## Quickstart

Make a profile with Chronon, without `--gecko-skip-idle` (that option leaves
out the samples of idle threads, and the viewer cannot tell they are
missing):

```sh
chronon run --format gecko -o profile.json -- your-program
chronon replay profile.bin -f gecko -o profile.json    # from a recording
```

Open it:

```sh
flamingo profile.json
flamingo --module github.com/you/app profile.json    # dim what is not yours
flamingo cpu.pb.gz                                   # pprof: no times, so the merged views only
perf script | inferno-collapse-perf | flamingo -     # folded stacks, from standard input
flamingo top --from 1.2s --to 1.4s --no-waiting profile.json   # the functions of a stretch, printed
flamingo top --json profile.json                     # the same for a program to read
flamingo folded profile.json > out.folded            # folded stacks, for other tools
flamingo before.json after.json                      # two profiles compared, on screen
flamingo diff before.json after.json                 # the same, printed
task run                    # the sample in this repository
task serve-wasm-site        # the browser page at http://127.0.0.1:8000/
```

| Key | What it does |
| --- | --- |
| `+` `-`, or the wheel | zoom in and out in time |
| `←` `→` (`h` `l`), or drag | move earlier and later; on a merged picture, select the box before or after |
| `↑` `↓` (`k` `j`), `PgUp` `PgDn` | select a thread; on a flame chart, the selected box's caller or callee |
| `,` `.` | on a flame chart, select the box before or after at the same depth |
| `0` | the whole profile |
| `Enter`, or a click on its row | open the selected thread's flame chart |
| `Esc` | back to the threads; on the threads, clear the search |
| `/` | search: type part of a function's name, then `Enter` |
| `n` `N` | go to the next or the previous match of the search |
| `w` | hide or show waiting, on the overview |
| `[` `]`, or a drag with the right button or with `Alt` | mark a range of time: its start at the left edge of the screen, its end at the right |
| `Space`, `a` | on the overview, mark the selected thread; take every mark away |
| `f` | the merged flame graph of the range and the marked threads; from a flame chart, of its thread |
| `t` | their functions, as a table |
| `c` | callers and callees of the selected function |
| on the merged graph: `Enter`, `Esc`, `i` | zoom into the selected box, back out, invert |
| on the table: `s`, `Enter` | order by own time, total or name; search for the selected function |
| `m` | with `--module`, dim what is outside the module, or not |
| `v` | of a pprof profile, its next sample type; of two profiles compared, the other side |
| `e` | write what is added up as folded stacks: to a file, or in a browser a download |
| `g` | show the whole legend, every group, on lines of its own; again to fold it |
| `?` | list the keys of the screen in view |
| `q` | quit |

The line under the title says what is under the mouse, or what is selected,
and its group. The rows and the time on screen follow the selection. The
[guide](./GUIDE.md) goes through each screen.

In a browser the page opens a profile of any of the three formats that you
choose from your disk, or drop on it, or the sample; two files are
compared. Buttons above the viewer press its keys, and a panel has the keys
and a field for your module. The file is read in the tab and handed to the program; it
is sent nowhere.

## How it works

| Part | What it does |
| --- | --- |
| `internal/ffprofile` | Reads the JSON into threads, functions, stacks and samples. Refuses what it does not know |
| `internal/pprof`, `internal/folded` | Read pprof, with a decoder of its own, and folded stacks, into functions, stacks and a weight for each stack: neither has times |
| `internal/formats` | Tells which of the three a file is from its bytes |
| `internal/report` | Adds a selection up with no screen: the table as text or JSON, and folded stacks. What `flamingo top` and `flamingo folded` print |
| `internal/profile` | What the pictures are made from: the time each sample covers, the groups, a thread's bars and flame boxes, a search, and a selection's time added up by stack: a merged tree, a function table, callers and callees. No GPU and no terminal |
| `internal/view` | The window of time, the GPU scene, a view with a row for each terminal row, and where names go over the picture |
| `internal/ui` | The program: a Bubble Tea model with the screens, the selection, the legend and the search |
| `cmd/flamingo` | Reads the file, or in a browser takes it from the page, and runs the program |
| `web/`, `scripts/` | The browser page, and its checks |

A profile says when each sample was taken, not how long it stands for. A
sample is drawn until the next one on its thread unless the two are too far
apart; then the time between is left empty, because nothing is known of it
([guide](./GUIDE.md#11-how-long-a-sample-lasts)).

The picture is the engine's: flamingo hands ntspanmap spans, one layer for
each group and one more for its dimmed twin, and the GPU adds them up and
colours them. Names are terminal text written over the picture's cells.
Zoomed out, a column of the picture is longer than many samples, so each
column of a row is drawn in one group's colour
([guide](./GUIDE.md#12-one-colour-to-a-column)).

## Testing

```sh
task ci           # everything CI runs: format, modules, lint, vet, tests, the browser page, notices, build, fuzz
task test-gpu     # every test, including those that draw (needs a GPU)
task fuzz         # the fuzz targets, 2 s each; DURATION=1m for longer
```

CI's Linux job has no GPU, so the tests that draw run in its macOS job. They
are behind the `webgpu` build tag: they compare pixels the GPU drew with the
colours the groups should have, and one drives the program's own render loop
through a change of screen, a late picture and a search.
`scripts/smoke-site.mjs` runs the browser build headless in Node, where there
is no WebGPU.

The fuzz targets read any bytes as a profile of each format, make the pictures' data from
any profile, add up any selection of any profile, move the window of time
with any run of zooms, drags and reveals, lay names out over any boxes, and
drive the whole program with any run of keys, mouse events, pastes and
terminal sizes.

`go run ./internal/tools/slice` cuts a small, scrubbed fixture out of a real
capture.

## Known limitations

- **`waiting (by name)` is a guess**, where the profile did not measure it.
  A thread is taken to be waiting, not working, when the function at the
  end of its stack is one of a short list of names that a parked thread sits
  in (`runtime.futex`, `runtime.epollwait`, `futex` and the like; the list
  is in `internal/profile/group.go`). A profile from Chronon 0.18 or later
  records which threads were on a CPU: then the group is `off CPU`, what was
  measured, and there is no guess. pprof and folded stacks record no such
  thing, and neither do two profiles compared.
- **Groups are by name too.** A name with a dot before any parenthesis is
  taken for a Go function, so a C symbol such as `do_work.cold` gets a group
  of its own.
- **Recorded profiles only.** No live profiles, and no control of the
  profiler.
- **pprof and folded stacks have no times**, so no overview and no flame
  chart: they open on the merged flame graph of the whole file. Their
  weights are in the file's own unit, and written as time only when that
  unit is one of time. pprof's labels are not read, so its samples are not
  told apart by thread, and a difference of two profiles, with values below
  zero, is refused.
- **Two profiles are compared whole.** There is no range or thread to pick
  of either on screen, and the changes are in fixed steps of colour, at 0.2,
  1 and 5 points of share.
- **Python's states are words, not pictures.** Whether a thread held the
  GIL or waited for it, and when the collector ran, are read from Chronon's
  markers and said on the line under the title; nothing is drawn of them.
  Exceptions, and a frame's own category, are not read, so a Python
  function with a dot in its name is still grouped as if it were Go's.
- **The whole file is in memory.** A capture of 2 seconds and 61 threads is
  3 MB and opens in a few hundredths of a second; ten times that is fine.

## Open Collaboration

Run `task ci` before submitting changes, and `task test-gpu` on a machine with
a GPU: CI runs it only on macOS. See [AGENTS.md](./AGENTS.md) for the
project's rules and invariants.

Contributions and feedback are welcome. Please follow our
[Code of Conduct](./CODE_OF_CONDUCT.md).

- [Report an issue](https://github.com/NimbleTerminal/flamingo/issues)
- [Submit a pull request](https://github.com/NimbleTerminal/flamingo/pulls)

## Acknowledgements

Draws with [`ntspanmap`](https://github.com/NimbleTerminal/ntspanmap) on the
[GoGPU organization](https://gogpu.io)'s
[`wgpu`](https://github.com/gogpu/wgpu) and `naga`. The program uses
[Charm](https://charm.land)'s Bubble Tea and Lip Gloss,
[`ntgpuimage`](https://github.com/NimbleTerminal/ntgpuimage),
[`ntpicture`](https://github.com/NimbleTerminal/ntpicture),
[`ntconsole`](https://github.com/NimbleTerminal/ntconsole)'s line editor, and
[`booba`](https://github.com/NimbleTerminal/booba), with
[Kitty](https://sw.kovidgoyal.net/kitty/) and [Ghostty](https://ghostty.org)
graphics support. The profiles are
[Chronon](https://github.com/hudson-trading/chronon)'s, in the
[Firefox Profiler](https://profiler.firefox.com)'s format. Repository and
site conventions follow ntspanmap.

## License

[MIT License](./LICENSE.txt). Dependency and browser runtime licenses are in
[THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md).

Copyright (c) 2026 [Neomantra Corp](https://www.neomantra.com).

----
Made with :heart: and :fire: by the team behind [Nimble Terminal](https://nimbleterminal.dev).
