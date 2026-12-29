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
- A selection that the keys move. On the overview `↑` `↓` `PgUp` `PgDn`
  select a thread, the rows follow, and `Enter` opens the selected thread,
  not the one under the mouse. On a flame chart `↑` `↓` select the caller or
  the callee of the selected box and `,` `.` the box before or after at its
  depth; the rows and the time on screen follow. A click selects. The line
  under the title describes the selection when the mouse is not over the
  picture.
- `n` and `N` go to the next and the previous match of the search, in time
  order, and the title says which of how many it is.
- `?` lists the keys of the screen in view.
- A selection for the merged views: `[` and `]` mark a range of time at the
  edges of the screen, as does a drag with the right button or with `Alt`
  held, and `Space` marks threads on the overview. Everything, when nothing
  is marked.
- The merged flame graph, `f`: the selection's stacks merged by function,
  widths by time. `Enter` zooms into a box and `Esc` back out, `i` inverts
  it, `w` leaves waiting out.
- The functions as a table, `t`: own time and total, as time and as a share
  of the selection, ordered by either or by name with `s`. `Enter` searches
  for the selected function.
- Callers and callees of the selected function, `c`: callers above it,
  callees below.
- The time added up is the time covered: a sample over an edge of the range
  counts up to the edge, and a hole between samples counts for nothing. A
  merged screen's title says which threads, what range, how much was
  sampled, and whether waiting is left out.
- `--module <path>` dims everything outside a Go module on every screen, and
  `m` shows it again.
- Reads pprof, as Go's `runtime/pprof` writes it, with a decoder of its own,
  and folded stacks, a stack and a count to a line; `flamingo -` reads
  standard input. The format is told from the file's bytes, gzipped or not.
- Neither of those says when a sample was taken, and no time is made up for
  them: such a profile opens on the merged flame graph of the whole file,
  has the table and callers and callees, and says in a line why it has no
  overview. Its weights are in the file's unit, written as time only when
  the unit is one of time. `v` goes to a pprof profile's next sample type.
- `flamingo top` and `flamingo folded` print a selection's functions and its
  folded stacks and exit, with `--from`, `--to`, `--thread`, `--search`,
  `--no-waiting` and `--type`. `top --json` carries the same numbers as the
  screen, with their unit, the selection, and what is a guess; its schema is
  in `docs/top-json.md`.
- `e` writes what the screen adds up as folded stacks: to a new file beside
  where the program was started, or in a browser as a download.
- `flamingo diff before after` prints what changed between two profiles,
  function by function, by share of each profile's total and not by weight.
  `--json` prints the schema `flamingo.diff/1`.
- Where a profile measured which threads were on a CPU, as Chronon 0.18
  writes into its gecko output, waiting is that: the group is `off CPU`, the
  time and not the function decides, and nothing about it is a guess, on
  screen or in `top --json`. A file in which no thread was ever on a CPU did
  not measure, and keeps `waiting (by name)`. The line under the title also
  says when a Python thread held the GIL or waited for it, and when the
  collector ran. `<stack truncated>` has a group of its own.
- The browser page is the program and little else: a bar, the viewer in the
  window's height, the keys in a panel. A row of buttons presses the
  viewer's keys, two files chosen or dropped are compared, and a field
  names your module, as `--module` does in a terminal.
- `flamingo before after` shows the two compared: the merged graph of one
  side, `v` for the other, with each box in the colour of how its share
  changed, in steps that are the legend's; and the table with the changes,
  the largest first.
