# flamingo guide

flamingo shows a recorded profile in a terminal, or a browser tab: every
thread over time, one thread's flame chart, and, of any range of time and any
threads you pick on those, the time added up. This guide goes from making a
profile to reading each screen, and says what each thing on them means and
what it does not.

1. [What a profile is, and what flamingo shows of it](#1-what-a-profile-is-and-what-flamingo-shows-of-it)
2. [Make a profile](#2-make-a-profile)
3. [The overview](#3-the-overview)
4. [A thread's flame chart](#4-a-threads-flame-chart)
5. [Search](#5-search)
6. [A selection: a range of time, and threads](#6-a-selection-a-range-of-time-and-threads)
7. [The merged flame graph](#7-the-merged-flame-graph)
8. [The functions](#8-the-functions)
9. [Callers and callees](#9-callers-and-callees)
10. [Colours and groups](#10-colours-and-groups)
11. [How long a sample lasts](#11-how-long-a-sample-lasts)
12. [One colour to a column](#12-one-colour-to-a-column)
13. [In a browser](#13-in-a-browser)
14. [Without a screen: `top`, `folded`, and writing a file](#14-without-a-screen-top-folded-and-writing-a-file)
15. [Two profiles, compared](#15-two-profiles-compared)
16. [Limits worth knowing](#16-limits-worth-knowing)

## 1. What a profile is, and what flamingo shows of it

A sampling profiler stops a program many times a second and writes down, for
each thread, the stack of functions it was in: the function that was running,
the one that called it, and so on down to where the thread began. A profile
is those samples.

flamingo draws them along time first, and adds them up when asked:

- **Which threads were busy, and when?** The overview.
- **What was this thread doing then?** Its flame chart.
- **Where did the time go, in this stretch, on these threads?** The merged
  flame graph, the table of functions, and a function's callers and callees.
  Other viewers add up the whole file. Here it is whatever you marked on the
  first two screens, and the whole file only if you marked nothing.

Everything on screen is the profile's own samples, with two exceptions that
are guesses and say so: which functions count as waiting
([section 10](#10-colours-and-groups)), and how long a sample stands for
([section 11](#11-how-long-a-sample-lasts)).

## 2. Make a profile

flamingo reads the Firefox Profiler's "processed profile" JSON, version 57,
gzipped or not. [Chronon](https://github.com/hudson-trading/chronon) writes
it, as it records or afterwards from a recording:

```sh
chronon run --format gecko -o profile.json -- your-program
chronon replay profile.bin -f gecko -o profile.json
```

It also reads two formats that say how much each stack weighs and not when:
pprof, which Go's `runtime/pprof`, `net/http/pprof` and `go test
-cpuprofile` write, and folded stacks, the lines of a stack and a count that
`inferno-collapse-perf`, `stackcollapse-perf.pl` and many profilers write.
Any of the three may be gzipped. Which it is is told from the file's bytes,
not its name.

```sh
flamingo cpu.pb.gz
perf script | inferno-collapse-perf | flamingo -
```

For Chronon: record without `--gecko-skip-idle`. That option leaves out the samples of
idle threads, and nothing in the file says so: a thread that slept would look
as if it had not existed.

Then:

```sh
flamingo profile.json
```

The repository has a small one to try, three threads of `gofmt` over 600 ms
cut from a real capture: `task run`, or `flamingo testdata/chronon-slice.json`.

A file that is not a profile it reads is refused with one line that says
what was found, before the screen is taken over:

```
flamingo: notes.json: not a Firefox Profiler profile this program reads: no meta.preprocessedProfileVersion
```

### A profile with no times

```
flamingo  cpu.pb.gz  merged flame graph  cpu (nanoseconds)  1.204 s
main.main  /src/app/main.go  self 0 ns  total 1.100 s  91% of the file
this file has no times: its samples are added up, and there is no overview and no flame chart  (2 of its 2 sample types: v for the next)
```

pprof and folded stacks have no time to draw along, and flamingo does not
make one up. Such a profile opens on the merged flame graph of the whole
file ([section 7](#7-the-merged-flame-graph)), with the table of functions
and callers and callees beside it, and a line under the detail says why
there is nothing else. Nothing can be marked: the selection is the file.

- **The unit is the file's.** The title names what the samples are weighed
  by and in what: `cpu (nanoseconds)`, `alloc_space (bytes)`,
  `samples (count)`. A weight is written as time only when the unit is one
  of time, as bytes when it is bytes, and otherwise as the number it is.
- **A pprof profile has several sample types**, a heap profile four. `v`
  goes to the next. The first shown is the one the file names, or its last,
  as pprof's own tools have it.
- **A function that was inlined** is a box below the function it was
  inlined into, as if it had been called. An address that was never given a
  function is named by the address.
- **Waiting is still a guess from names**, and `w` still leaves it out.

Of the JSON, only Chronon's output has been tried. Another writer's file of the same
version should read: without Chronon's record of its real sampling interval,
the file's `meta.interval` is used, and a sample with no weight counts as
one.

## 3. The overview

```
flamingo  profile.json  61 threads  2.024 s
thread gofmt 1929873  1.204 s  go/printer.(*printer).expr  15 frames  ■ go/printer     ■ waiting (by name)  ■ other  +11 more (g)
     gofmt 1929873 ▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇
     gofmt 1929884 ▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇▇
+/- zoom  ←/→ pan  ↑/↓ select  0 all  w waiting  / search  [ ] range  f graph  t table  g groups  enter open  ? keys  q quit
```

- **The title** names the file, counts the threads that have samples, and
  gives the length of the profile. Zoomed in, it also gives the part of the
  profile on screen.
- **The line under it** says what is under the mouse: the thread, the time,
  the function the thread was in and how deep its stack was, and that
  function's group in its colour, and what the profile measured of the
  thread then, where it did ([section 10](#10-colours-and-groups)). With the mouse elsewhere, or once a key
  has moved the selection, it says what is selected: the thread, how long it
  was sampled for, and how much of that is in the waiting group. To its
  right is the legend, as many groups as fit.
- **A row is a thread**, with its name and id on the left. The threads that
  did the most work, the most time outside the waiting group, come first.
- **One thread is selected**, the first to begin with, and its name is
  marked. A terminal too narrow for names has `▸` beside its row.
- **A row's colour at a time** is the group of the function the thread was
  in then: the last function of its stack.
- **An empty stretch** is time the thread was not sampled: before it
  started, say.

Keys: `+` and `-` zoom about the middle of the screen, and so does the wheel.
`←` and `→` move a quarter of the screen, and dragging the picture moves it
with the pointer. `↑` and `↓` select the thread above or below, `PgUp` and
`PgDn` one a screen away, and the rows scroll as far as keeps it on screen. A
click on a thread's name selects it too. `0` shows the whole profile again.
`w` hides the waiting group, which is most of what a pool of threads does,
and shows it again. `?` lists the keys of the screen in view over the
picture, and any key takes the list away.

## 4. A thread's flame chart

`Enter` opens the selected thread. A click on a thread's row of the picture
selects and opens it. `Esc` goes back, to the same thread selected. The time
on screen is kept both ways, so you can find a moment on the overview and
look inside it.

- **A row is a depth of the stack.** The top row is where the thread began;
  each row below is what the one above called.
- **A box is one function, for as long as it stays on the stack.** A caller
  is one box while it calls different things, from whatever lines.
- **A box's name** is written in it where the box is at least four cells
  wide, without the path to its package (`printer.(*printer).expr`), and cut
  with `…` where it does not fit. The line under the title has the whole
  name of the box under the mouse, its file, how long the box lasts and its
  depth.
- **The numbers on the left** are depths, every fifth, and the selected
  box's.
- **One box is selected**: the root that is on screen, when the thread
  opens. Its name is in bold after a `▸`, and a box too narrow for a name
  has the `▸` alone. The line under the title describes it while the mouse
  is not over the picture.
- **The rows scroll** as deep as the deepest stack in the time on screen.

`↑` selects the box's caller, the one above it. `↓` selects its callee at
the time the selection is looked at from, which is where it was last
clicked or arrived at; where the box calls nothing then, `↓` goes to the
nearest box of the next depth on screen. `PgUp` and `PgDn` go a screen of
depths. `,` and `.` select the box before and the box after at the same
depth, whatever called it. A click selects the box under it. The rows and
the window of time follow the selection: a key that cannot move it still
brings it back on screen. `←` and `→` move the time, as on the overview, and
leave the selection where it is.

`f` and `t` add this thread's time up, as a merged flame graph and as a
table of functions, and `c` shows the callers and callees of the selected
box's function ([sections 6 to 9](#6-a-selection-a-range-of-time-and-threads)).

A box is the samples agreeing, not a call. If a function returned and was
called again between two samples, by the same callers, the two calls are one
box: the profile cannot tell them apart.

## 5. Search

`/` opens a line in place of the keys. Type part of a function's name and
press `Enter`. The text is taken as it is, not as a pattern, and matches
anywhere in a name whatever the case: `(*printer).` finds the methods of
`printer`.

- On a **flame chart** the boxes of matching functions keep their colour,
  and the rest are dimmed.
- On the **overview** a thread keeps its colour wherever a matching function
  is anywhere on its stack, not only at the end of it. This is where, and on
  which threads, the function was running.
- The **title** says how many functions match, and what share of all the
  sampled time, over every thread, has one of them on the stack.

`n` goes to the next match and `N` to the one before, in time order and
around from the last to the first, and the title says which it is:
`match 3 of 236`. On a flame chart a match is a box of a matching function,
and `n` selects it, from the selected box on. On the overview a match is a
stretch of a thread with a matching function on its stack; `n` selects the
thread, and goes on from the match it last went to while that is on screen,
and otherwise from where the screen starts. Either way the time on screen
moves only if the match is not on it.

A search stays on as you open and leave threads. `/` and `Enter` with nothing
typed clears it, and so does `Esc` on the overview. `Esc` while typing closes
the line and keeps the search there was. The line edits like a shell's:
`Ctrl+A`, `Ctrl+E`, `Ctrl+W`, `Ctrl+U`, `Ctrl+K`, and a paste goes in as one
line.

## 6. A selection: a range of time, and threads

The merged screens add up a selection: a range of time and a set of threads.
To begin with it is everything.

- **A range.** `[` puts its start at the left edge of the screen and `]` its
  end at the right edge, so to mark what is on screen press both. With a
  mouse, drag with the right button, or with `Alt` held: a plain drag moves
  the time. A line above the picture shows where the range is, and the title
  says from when to when and how long. `Esc` on the overview takes the range
  away, and pressed again the search. It works on a flame chart too.
- **Threads.** On the overview `Space` marks the selected thread, with a `•`
  beside its row, and takes the mark away again. `a` takes every mark away.
  With none marked the selection is every thread. From a flame chart it is
  that chart's thread, whatever is marked.

The time added up is the time covered, as the pictures draw it
([section 11](#11-how-long-a-sample-lasts)): a sample that crosses an edge of
the range counts up to the edge, and a hole between two samples too far
apart counts for nothing. So a selection's time can be less than its range
times its threads, and its title says how much was sampled.

## 7. The merged flame graph

`f` opens it, from the overview or from a flame chart.

```
flamingo  profile.json  merged flame graph  1 of 61 threads  1.200 s to 1.400 s  187.21 ms sampled
```

- **There is no time across.** A box's width is its share of the selection's
  time. The title says what was added up: which threads, what range, how
  much time was sampled in it, and `without waiting (by name)` when waiting
  is left out.
- **A row is a depth of the stack**, the root at the top, as on a flame
  chart. Stacks that have the same functions from the root down are one box,
  whenever and on whichever thread they were sampled.
- **A function's callees are side by side under it**, the heaviest first.
  What is left of a box past its callees is the function's own time.
- **The line under the title** says of the box that is selected, or under
  the mouse: its function and file, its own time, its total, and the total
  as a share of the selection.

`↑` selects the caller and `↓` the heaviest callee. `←` and `→`, or `,` and
`.`, select the box before and after on the same row: there is no time here
for the arrows to move. `Enter` zooms into the selected box, which then
fills the width, and `Esc` zooms back out, and from all of it goes back. `0`
shows all of it. `w` leaves waiting out, or counts it: most of what a pool
of threads does is wait, and the graph is of what is left. A search dims the
boxes that do not match, as on a flame chart, and its share in the title is
of the selection.

`i` inverts the graph: the top row is the functions that stacks ended in,
and below each is what called it. It answers "what is this time spent in,
whoever asked for it". Inverted, a box has no time of its own to speak of.

## 8. The functions

`t` opens the selection's functions as a table, from the same screens, and
from the merged graph.

```
        self              total          group                function
▸  169.68 ms   57%   169.68 ms   57%  ■ waiting (by name)  runtime.futex
    15.49 ms    5%    18.09 ms    6%  ■ go/token           go/token.(*FileSet).PositionFor
```

- **self** is the time the function was the last of the stack.
- **total** is the time it was anywhere on the stack. A function that calls
  itself is on a stack several times, and that stretch still counts once.
- **The shares** are of the selection's time.

`s` orders the table by own time, by total, and by name. `Enter` makes the
selected function the search, so that every screen lights it up. `n` goes to
the next row that matches a search.

## 9. Callers and callees

`c` shows the function that is selected, a box on any picture or a row of
the table: the function across the row numbered 0, what called it on the
rows above, each caller over what it called, and what it called on the rows
below. The widths are shares of the time the function was on the stack.

Where a function is on a stack more than once, it is the outermost of its
frames that is the row numbered 0: the others are among its callees, and it
is never its own caller. `Enter` or `c` on another box shows that function's
callers and callees, and `Esc` goes back through them.

## 10. Colours and groups

Every function belongs to a group, and a group has one colour on both
screens.

- **A Go function's group is its package**: `go/printer.(*printer).expr` is
  of `go/printer`. A name is taken for Go's when it has a dot before any
  parenthesis or bracket.
- **Any other function's group is its file**, by its base name, or `other`
  when the profile names none.
- **`waiting (by name)`** is a short list of functions that a parked thread
  sits in: `runtime.futex`, `runtime.usleep`, `runtime.epollwait`,
  `runtime.notesleep` and their like, and C's `futex`, `epoll_wait`,
  `nanosleep` and `poll`. A sample is waiting when the function at the end
  of its stack is one of them. The list is in `internal/profile/group.go`.

The twelve groups with the most time at the end of a stack have their own
colours, most time first. The rest share `other`.

The legend beside the detail line has room for a few groups and counts the
rest: `+11 more (g)`. `g` gives the legend lines of its own with every
group, and `g` again folds it.

**Your own module.** Started with `--module` and a Go module's path,
flamingo dims everything outside it, on every screen:

```sh
flamingo --module github.com/you/app profile.json
```

A function is in the module when its package is the module's path or under
it. Go's main package is called `main` in a profile whatever module it is
in, so it is taken to be yours. `m` shows everything again, and the title
says when the rest is dimmed.

Waiting is a guess from names, which is why the group is called what it is:
a thread blocked in a function that is not on the list shows as working.

**Where the profile measured it, there is no guess.** Chronon, from 0.18,
records at each sample whether the thread was on a CPU, and writes it into
the profile. flamingo reads that, and for such a profile:

- the group is called `off CPU`, and it is the time the thread was measured
  to be off one, whatever function it was in. No function is waiting by its
  name;
- `w` hides that time, the merged views leave it out, and `flamingo top`
  says how much of it there is and that it is no guess;
- the line under the title says of the time under the mouse `on CPU` or
  `off CPU`, and for a Python program also `has GIL`, `waiting for GIL` and
  `GC collecting`, which Chronon records too. The selected thread's line
  has how long each was.

The two can differ a good deal. In one capture of a Go program the list of
names found 9.0 s of waiting, and the profiler had measured 12.0 s off a
CPU: a thread blocked in a system call is in no function on the list.

A file counts as having measured when some thread in it was ever on a CPU.
An older Chronon wrote every thread as off a CPU from first sample to last,
which says nothing, and for those files the guess stays, under its name.

A frame called `<stack truncated>` is Chronon's mark of a stack too deep to
capture whole. It is no function, and has a group of its own,
`(stack cut short)`.

## 11. How long a sample lasts

A profile says when each sample was taken, not how long the thread stayed
there. flamingo draws a sample until the next one on its thread. That is
right when samples come at the sampler's steady interval, and wrong across a
stretch with no samples, which must not be drawn as if the thread had been
in one place throughout.

So two samples too far apart leave a hole. The first is drawn for one
sampling interval and the time after it is empty.

- **Too far** is more than five intervals. The interval is the one Chronon
  measured, when the file has it (it can be well above the one asked for),
  and the file's own otherwise.
- **Merged samples.** Chronon writes a run of identical idle samples as two
  entries, the first and the last, with a count each. Two neighbours with
  the same stack may be such a pair, so they are allowed to be as far apart
  as their counts say, and five times that before there is a hole. A thread
  that slept for 600 samples is one unbroken bar.

The last sample of a thread is drawn for one interval.

## 12. One colour to a column

Zoomed out, one column of the picture is longer than many samples, and a
thread can be in several groups within it. The engine underneath adds the
colours of everything in a cell, and the sum of blue and orange is neither:
it is a colour no group has.

So each column of a row is drawn in one group's colour:

- what matches the search, if anything in the column does, so that a match
  is never lost by zooming out;
- otherwise the group with the most time in the column.

Time that is empty stays empty: a column that is half hole is drawn half as
strong.

The cost is that a thread which mostly waits looks as if it only waits,
until you zoom in. `w` hides the waiting, and then the work in those columns
shows.

## 13. In a browser

The same program runs in a browser tab, in
[booba](https://github.com/NimbleTerminal/booba)'s terminal, drawing with
WebGPU: <https://nimbleterminal.github.io/flamingo/>, or from a checkout,

```sh
task serve-wasm-site    # http://127.0.0.1:8000/
```

The page is the program and little else: a bar, the viewer in the rest of
the window, and a line of status.

- **Open…** takes a profile from your disk, and so does dropping one on the
  page. **Sample** opens the one that comes with it.
- **Compare…** takes two files, as does dropping two: the two-profile view
  of [section 15](#15-two-profiles-compared). The first is before and the
  second after, in the order the browser gives them, which is by name; `⇄`
  in the bar compares them the other way round.
- **The row of buttons** above the viewer presses the viewer's keys: Graph
  is `f`, Table is `t`, and so on, each with its key written on it. They do
  what the key does on the screen you are on, and no more: the page does not
  know which screen that is.
- **Keys** opens a panel beside the viewer with the keys, by screen, what
  the page reads, and a field for **your module**: the path of a Go module,
  outside which everything is dimmed, as `--module` does in a terminal. It
  is kept in this browser, and `m` in the viewer shows everything again.

The page reads a file in the tab and hands its bytes to the program
(`cmd/flamingo/open_js.go`). Nothing is uploaded: the page is static files,
and there is no server to send a profile to. The viewer shows what it is
given for as long as it runs, so opening something else while a profile is
open loads the page again: what was chosen is kept in the browser's own
storage for the moment that takes.

It needs a browser with WebGPU (a current Chrome, Edge or Safari), on HTTPS
or localhost. Without one the terminal still starts, and says there is no
GPU.

## 14. Without a screen: `top`, `folded`, and writing a file

Two commands print what the merged screens show, and exit. They never take
over the screen, so a script or an agent can use them.

```sh
flamingo top profile.json                                  # the functions, as a table
flamingo top --from 1.2s --to 1.4s --no-waiting profile.json
flamingo top --json --thread 1929884 profile.json          # for a program to read
flamingo folded --search printer profile.json > out.folded # folded stacks
```

| Option | What it does |
| --- | --- |
| `--from`, `--to` | The range of time, from the profile's start: `1.2s`, `1400ms`, or seconds as a number |
| `--thread` | A thread, by its id or its name. Give it again for another. All of them otherwise |
| `--search` | Keep only what has a function whose name contains the text on its stack |
| `--no-waiting` | Leave out what ends in a waiting function, which is a guess from its name |
| `--type` | Of a pprof profile, the sample type by its name |
| `top` only: `--json`, `--sort`, `--limit` | JSON; the order, `self`, `total` or `name`; the most rows (30, or all with `--json`) |

The options may come before the profile or after it. The numbers are those
of the screens for the same selection, added up by the same code. A search
differs: on screen it dims what does not match, and here, where there is
nothing to dim, it keeps only the stacks that match.

The JSON carries what its numbers are of and in, and which of them rest on a
guess: [its schema](docs/top-json.md).

`flamingo diff before after` prints what changed between two profiles
([section 15](#15-two-profiles-compared)), with the same options applied to
both:

```
before  before.json: 198.94 ms sampled, from 0 ns to 296.79 ms of 593.57 ms, on 3 of 3 threads, without waiting (by name)
after   after.json: 485.78 ms sampled, ...
compared by share of each side's total, not by weight: a change is in points of share, after less before
    self   before → after     total   before → after  group      function
    -8.9     11.1% → 2.2%      -8.9     11.1% → 2.2%  ...        internal/runtime/syscall/linux.Syscall6
```

It compares shares, because two captures are rarely the same length: a
function with twice the time in a capture twice as long has not changed. Each
side's total is printed, so a share can be turned back into time. A function
is matched by its name and its file, and one that only one profile has is
marked `(only before)` or `(only after)`, with nothing on the other side.
The largest changes of own share come first, whichever way they went;
`--sort total-change`, `self`, `total` or `name` orders it otherwise.

Folded stacks are the stack's functions from the root with semicolons
between them, a space, and the weight: for a timed profile, nanoseconds of
time covered. They are what `flamegraph.pl`, inferno and speedscope read,
and flamingo reads them back, though without times.

**From the program**, `e` writes what the screen adds up, or would add up
if a merged screen were opened from it, as the same folded stacks: to a file
beside where flamingo was started, named for the profile and the range, and
never over a file that is there. The title says where it went. In a browser
it is a download from the page. Nothing is sent anywhere.

## 15. Two profiles, compared

```sh
flamingo before.json after.json      # on screen
flamingo diff before.json after.json # printed
```

```
flamingo  two profiles  merged flame graph of after  after.json: 485.78 ms  against before  before.json: 198.94 ms  by share
■ −5 or more  ■ −5 to −1  ■ −1 to −0.2  ■ about the same  ■ +0.2 to +1  ■ +1 to +5  ■ +5 or more  ■ a function the other side has not
two profiles, compared by share of each one's total: a change is the share after less the share before, in points  (v: before)
```

Two profiles are compared by share, not by weight. Two captures are rarely
the same length, so a function with twice the time in a capture twice as
long has not changed: what can be set beside each other is its share of what
each capture recorded. Each side's total is in the title, so a share can be
turned back into a weight. The two may even be in different units, time and
counted samples say.

- **It is all of each file**: every thread and all the time of a profile
  that has times, and of a pprof profile the sample type it shows first.
  There is no overview and no flame chart, since two captures' time cannot be
  laid side by side.
- **The merged graph is of one side**, after to begin with, and `v` shows
  the other. The boxes and their widths are that side's.
- **A box's colour is how its share changed**, after less before, in points
  of share: three blues for less, grey for about the same, three warm
  colours for more. The steps are the legend's, at 0.2, 1 and 5 points, and
  a box is in exactly one of them: there are no shades between. The line
  under the title has the number.
- **A box is matched by its whole stack**: the same functions, by name and
  file, from the root. A stack the other side has not is a change from
  nothing. The last colour is for a function the other side has nowhere at
  all.
- **Zoomed out**, a column that holds several boxes is drawn as the one
  whose change is largest, so a change is never averaged away.
- **The table**, `t`, has every function of either side: the change of its
  own share, its own share before and after, and the same of its total. The
  largest change comes first, whichever way it went; `s` orders it
  otherwise.
- **Callers and callees**, `c`, are of the side on screen, in the groups'
  colours. The graph cannot be inverted: inverted, a box is of many stacks,
  with no one stack of the other side to be compared with.

`w` leaves waiting out of both sides, which changes every share, and `e`
writes the side on screen as folded stacks.

## 16. Limits worth knowing

- **The whole file is read into memory.** The capture the sample was cut
  from, 2 seconds of 61 threads and 41,474 samples, is 3 MB and opens in a
  few hundredths of a second. Ten times that is comfortable.
- **Every picture has new spans.** The engine takes its spans once, so each
  picture is a new set, made for the rows and time on screen: about a
  hundredth of a second for 20,000 spans.
- **Deep stacks scroll.** A row is a terminal row, so a stack 700 deep is
  many screens; the rows stop at the deepest stack in the time on screen.
- **One process's interval.** A file with several processes uses the first
  one's measured interval for all of them.
- **A terminal narrower than 60 cells** has no names beside the overview's
  rows, and one narrower than 8, or with no row to spare for a picture, is
  told it is too small.
