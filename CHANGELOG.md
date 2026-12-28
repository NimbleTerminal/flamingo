# Changelog

## `0.1.0` — unreleased

- First version, under the MIT license: the program `flamingo`
  (`nimbleterminal.dev/flamingo/cmd/flamingo`), a viewer of recorded
  profiles in a terminal and in a browser, drawn with ntspanmap.
- Reads Firefox Profiler "processed profile" JSON, version 57, gzipped or
  not, as Chronon writes with `--format gecko`. The sampling interval is
  Chronon's measured one where the file has it. A file of another version or
  shape is refused in one line before the screen is taken over. Control
  characters in the names a file gives are replaced.
- The overview: a row for each thread, the busiest first, coloured by the
  group of the function the thread was in. `w` hides the waiting.
- A thread's flame chart, opened with `Enter` or a click: a row for each
  depth, a box for a function while it stays on the stack, and its name
  written in it where it fits. The rows scroll as deep as the time on screen
  is.
- A sample is drawn until the next on its thread, and the time between two
  that are too far apart is left empty. Entries that Chronon merged out of a
  run of samples are as far apart as their counts allow.
- Groups: a Go function's package, another function's file, and
  `waiting (by name)` for a short list of functions a parked thread sits in.
  The twelve groups with the most time have their own colours. `g` shows the
  whole legend, and the line under the title names the group under the
  mouse.
- Search by function name, `/`: plain text, any case. Both screens dim what
  does not match, and the title says how many functions match and their
  share of the sampled time.
- Zoomed out, each column of a row is drawn in one group's colour: what
  matches the search, or else whatever has the most time there.
- The same program in a browser (`GOOS=js GOARCH=wasm`), through booba: the
  page reads a profile chosen from disk, dropped on it, or its sample, and
  hands the bytes to the program. Nothing is uploaded.
- Fuzz targets for the reader, the model, the window, the label layout, the
  column sampler and the whole program.
