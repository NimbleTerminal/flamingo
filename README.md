# flamingo

A terminal viewer for recorded profiles, drawn on the GPU with
[ntspanmap](https://nimbleterminal.dev/ntspanmap). It shows every thread of a
profile over time, one thread's flame chart with the functions' names in the
boxes, and where a function you search for was running.

It is an exploration: small, and expected to change.

    flamingo profile.json

## Making a profile

flamingo reads Firefox Profiler JSON ("processed profile", version 57),
gzipped or not. [Chronon](https://github.com/hudson-trading/chronon) writes
it:

    chronon run --format gecko -o profile.json -- your-program
    chronon replay profile.bin -f gecko -o profile.json

Record without `--gecko-skip-idle`. That option leaves out the samples of
idle threads, and the viewer cannot tell that they are missing.

Only Chronon's output has been tried. A file in another version of the
format, or of another shape, is refused with a line that says what was found.

## The two screens

**The overview** has a row for each thread, the busiest first, and time
across. A thread's row is coloured by the group of the function it was in:
a Go function's package, or for other code the file it is from.

**The flame chart** of one thread has a row for each depth of the stack, the
root at the top. A box is one function for as long as it stays on the stack,
in its group's colour, with its name where it fits.

The groups with the most time have their own colours; the rest are `other`.
A group has the same colour on both screens. The legend names as many as fit
beside what is under the mouse, and `g` gives it lines of its own for all of
them. The line under the title also names the group of what is under the
mouse.

Zoomed out, one column of the picture is longer than many samples. A column
of a row is then drawn in one group's colour, not a mix: what matches the
search if anything there does, and otherwise whichever group has the most
time there. So a thread that mostly waits looks as if it only waits until you
zoom in, or hide waiting with `w`.

`waiting (by name)` is a guess. A thread is taken to be waiting, not working,
when the function at the end of its stack is one of a short list of names that
a parked thread sits in (`runtime.futex`, `runtime.epollwait`, `futex`, and
the like; the list is in `internal/profile/group.go`). The profile's own
record of what a thread was doing is not read.

## Keys

| Key | What it does |
| --- | --- |
| `+` `-`, or the wheel | zoom in and out in time |
| `←` `→` (`h` `l`), or drag | move earlier and later |
| `↑` `↓` (`k` `j`), `PgUp` `PgDn` | scroll the rows |
| `0` | the whole profile |
| `Enter`, or a click, on a thread | open its flame chart |
| `Esc` | back to the threads; on the threads, clear the search |
| `/` | search: type part of a function's name, then `Enter` |
| `w` | hide or show waiting, on the overview |
| `g` | show the whole legend, every group, on lines of its own; again to fold it |
| `q` | quit |

A search is plain text, matched anywhere in a function's name, whatever the
case. On the flame chart the boxes of matching functions keep their colour
and the rest are dimmed. On the overview a thread keeps its colour wherever a
matching function was anywhere on its stack. The title says how many
functions match and what share of all the sampled time has one on the stack.
`/` and `Enter` with nothing typed clears it.

The line under the title says what is under the mouse.

## What a row of the overview means

A profile says when each sample was taken, not how long it stands for. A
sample is drawn until the next one on its thread, unless the two are too far
apart: more than five sampling intervals, or for two samples with the same
stack, which Chronon may have merged out of a longer run, more than five
times what their counts allow. Then the time between them is left empty: the
thread was not sampled there, and nothing is known of it.

## What it does not do

- Live profiles, or control of the profiler.
- Chronon's binary format, or its query index.
- Merged views: a flame graph of all time, top functions, callers and
  callees, a difference of two profiles.
- Python's states (the GIL, garbage collection, exceptions) and the
  profile's markers.
- Profiles too large to hold in memory. A capture of 2 seconds and 61
  threads is 3 MB and opens in a few hundredths of a second.

## Building and testing

It needs Go 1.27, a GPU, and for a sharp picture a terminal with the Kitty
graphics protocol (Ghostty, Kitty); elsewhere the picture is drawn in half
blocks. So far it has been run under a terminal recorder and in a headless
Chrome, not in a terminal window. ntspanmap is used from a checkout beside
this one (`../ntspanmap`).

    task build      # ./flamingo
    task test       # the tests that need no GPU
    task test-gpu   # every test, including those that draw
    task ci         # vet, test, build

`go run ./internal/tools/slice` cuts a small, scrubbed test fixture out of a
real capture.

## In a browser

The same program runs in a browser tab, in
[booba](https://github.com/NimbleTerminal/booba)'s terminal, drawing with
WebGPU:

    task serve-site     # builds web/ and serves it at http://127.0.0.1:8000/

The page opens a profile you choose from your disk, or drop on it, or a small
sample. The file is read in the tab and handed to the program
(`cmd/flamingo/open_js.go`); it is sent nowhere. It needs a browser with
WebGPU (a current Chrome, Edge or Safari) and Node for the build's checks.

    task wasm           # compile and vet for js/wasm
    task test-wasm      # the tests under Node
    task check-site     # the browser build, headless: no picture there

Only `web/index.html`, `site.css` and `site.js` are kept in the repository;
the rest of `web/` is built.

The search line is `ntconsole`'s editor, not the Bubbles text input: that one
brings in a clipboard module that does not build for a browser. Keep it out.
