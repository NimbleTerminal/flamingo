# Later

Things flamingo does not do, that what it does should not close off. Each is
a note on how it would fit, not a plan.

## Live profiles

Poll a `net/http/pprof` endpoint, and so ntprobe's `httpprobe` once it serves
pprof, and show what comes back. A key freezes it.

- A pprof profile has no times, so each poll is a whole untimed profile
  (`profile.Profile.Measures`). Two ways to use them. As they come: the
  merged graph of the last poll, replaced each time. Or as a time axis of
  polls: each poll's difference from the one before is a stretch of time on
  one row, which is the overview's shape, and would make a selection of
  polls mean what a selection of time means now.
- What already allows it: `Weigh`, `Merged`, `Functions` and the rest are
  functions of a profile and a selection, and keep nothing. A merged screen
  holds its weights with a count of how many times they were made
  (`ui.merged.made`), and is made again when that changes, which is what `w`
  does today and a poll would do.
- What would have to change: the model takes one profile for life
  (`ui.New`). A second profile needs the groups' colours kept stable between
  them, since a grouping is made from one profile's weights, and the
  selection of a box kept by its function and not by its index.
- Frozen is the default state of everything now, so the freeze key only
  stops the replacing.

## The view in the page's address

In the browser build, the window of time, the range, the marked threads, the
open thread, the search, the screen and its order would go in the URL's
fragment, so that a link opens what the sender saw.

- The state is small and already in one place: `ui.place` and the fields
  beside it in `ui.Model`.
- It can name a thread only by its id and a box only by its function and
  path, since indexes are not stable between two readings of a file.
- The fragment says nothing of which file: the page does not upload one, so
  the receiver opens their own copy, and a link to a view of the wrong file
  must be refused in a line and not shown.
- The program would hand the page a string on every change (`cmd/flamingo`,
  as `save` hands it a file) and take one at start.

## `flamingo inspect`

Page through a file's raw tables, and show why a file was refused: where in
it, and what was there.

- The readers refuse in one line today and keep nothing of where. Each
  would return a position with its refusal: a JSON path, a line number, a
  byte offset and a field number.
- It is a third command beside `top` and `folded` (`cmd/flamingo/headless.go`),
  and prints.

## A density strip, or a heat map, to choose a range from

A row above the overview that shows how busy every thread together was at
each moment, or Flamescope's grid of seconds by fractions of a second, as
another way to see where a range is worth marking.

- It is a picture of weights along time, which `Weigh` gives for any range:
  a column is the selection of that column's stretch of time.
- It would go to the engine as the overview does, a row of spans, with the
  strength of a cell its share of busy time. That needs the engine's
  additive mode, which the screens avoid now so that a cell is in a colour
  the legend has: one colour, of varying strength, with a legend that says
  so, keeps that rule.
- The range's ruler row is where it would sit.

## A source view

Where a profile names files and lines and the source is on disk, show a
function's lines with the time on each. Terminal only: a page has no disk.

- `profile.Func` has a file and the line the function starts on. A sample's
  own line is in the Firefox Profiler format's frame table and in pprof's
  `Line`, and neither reader keeps it: stacks are merged by function, which
  is what makes a box of a caller that calls from two lines. Keeping lines
  means a second, finer weight by frame beside the one by function, not a
  change to the stacks.
- A file's path in a profile is the build machine's. It needs a rule for
  finding it here, such as a prefix to replace, and must say when it shows a
  file that may not be the one that was built.

## The model as a component

Other NimbleTerminal programs would show a profile inside their own screen.

- `ui.Model` is a Bubble Tea model that takes the whole screen (`AltScreen`,
  the mouse) and quits on `q`. As a component it would be given a size and a
  place, pass up the keys it does not use, and leave quitting to its host.
- What is already separable: `internal/profile` and `internal/report` have
  no screen, and `internal/view` knows pictures and nothing of profiles.
- flamingo is `internal/` throughout. A component is a public package, with
  a promise about its API that an exploration should not make yet.
