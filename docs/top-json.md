# `flamingo top --json`

`flamingo top --json` prints one JSON object: the functions of a selection
of a profile, with what the selection is and what the numbers are in. It is
meant for a program, or an agent, that has no terminal to look at.

```sh
flamingo top --json --from 1.2s --to 1.4s --no-waiting profile.json
```

answers "what was busy between 1.2 s and 1.4 s". The numbers are the ones
the table on screen shows for the same selection: both are added up by the
same code (`internal/report`, `TestTheTableHasTheNumbersTheCommandPrints`).

## Schema `flamingo.top/1`

A field may be added without a new version. One is never taken away, or
given another meaning, without one.

| Field | Type | What it is |
| --- | --- | --- |
| `schema` | string | `"flamingo.top/1"` |
| `file` | string | The profile's name, without its directory; `standard input` for `-` |
| `timed` | boolean | Whether the file says when its samples were taken. pprof and folded stacks do not |
| `measure` | string | What the weights are of. For a timed profile, `"time covered by samples"`. Otherwise the file's own name for it: pprof's sample type (`cpu`, `alloc_space`), or `samples` for folded stacks |
| `unit` | string | What every weight is in: `nanoseconds` for a timed profile, otherwise the file's (`nanoseconds`, `bytes`, `count`). Every weight is a whole number of it |
| `selection` | object | What was added up, below |
| `total` | number | The selection's weight: what the options keep of it |
| `no_stack` | number | How much of `total` is of samples with no stack, which no function has |
| `waiting` | object | `total`: how much of `total` is waiting. `by`: how that was told. `guess`: whether it is a guess. Of a profile that recorded which threads were on a CPU (Chronon 0.18 and later), it is the time they were measured to be off one, `by` says so, and `guess` is `false`. Otherwise it is what ends in a function a parked thread sits in, `by` is `"function name"`, and `guess` is `true`. It is 0 with `--no-waiting`, which left it out |
| `guesses` | array of strings | What the file does not say and flamingo has taken to be so, a sentence each: waiting, unless the profile measured it, and for a timed profile how long a sample lasts. It may be empty |
| `functions` | array | The rows, below, in the order of `--sort` (own weight by default), at most `--limit` of them (all by default) |
| `functions_in_selection` | number | How many rows there are before any limit |

`selection`:

| Field | Type | What it is |
| --- | --- | --- |
| `from_ns`, `to_ns` | number | The range of time, in nanoseconds from the profile's first sample. Absent for a profile with no times |
| `profile_ns` | number | How long the profile is. Absent for a profile with no times |
| `threads` | array | The threads that are in and have samples, each `{"tid": number, "name": string}`. Absent for a profile with no times |
| `threads_in_profile` | number | How many threads the profile has with samples |
| `search` | string | The text of `--search`, when one was given: only what has a function whose name contains it on its stack is added up |
| `waiting` | string | `"counted"`, or `"left out"` with `--no-waiting` |

A row of `functions`:

| Field | Type | What it is |
| --- | --- | --- |
| `name` | string | The function's name, with any control characters replaced |
| `file`, `line` | string, number | Where it is defined, when the profile says |
| `group` | string | What the screens colour it by: a Go function's package, or for other code its file |
| `waiting_by_name` | boolean | Present and `true` for a function that is taken to be one a parked thread sits in. A guess from the name, and never present of a profile that measured waiting |
| `self` | number | The weight with the function last on the stack |
| `total` | number | The weight with it anywhere on the stack. A stretch counts once however many times the function is on the stack then |
| `self_share`, `total_share` | number | The same as shares of the selection's `total`, 0 to 1 |

## What the time is

For a timed profile the weights are time covered: a sample is taken to last
until the next one on its thread, and for one sampling interval where the
next is too far off to trust, so a stretch in which a thread was not sampled
counts for nothing. A sample that crosses an end of the range counts up to
the end. `total` is therefore at most the range times the threads, and
usually less.

## The other options

`--thread` takes a thread's id or its name, and may be given more than once.
`--type` chooses a pprof profile's sample type by its name. A profile with
no times has no range and no threads to choose: `--from`, `--to` and
`--thread` are refused for one, in a line, with status 1.

`flamingo folded` takes the same options and prints the same selection as
folded stacks, a stack and its weight to a line, in the unit above.

## `flamingo diff --json`: schema `flamingo.diff/1`

`flamingo diff before after` compares two profiles, with the same options
applied to both. It compares shares and not weights: two captures are rarely
the same length, so more time in a function may only be more time recorded.

| Field | Type | What it is |
| --- | --- | --- |
| `schema` | string | `"flamingo.diff/1"` |
| `before`, `after` | object | Each side: `file`, `timed`, `measure`, `unit`, `selection` and `total`, as in `flamingo.top/1`. The two may be in different units: their shares are still compared |
| `compared` | string | What the changes are changes of, in a sentence |
| `guesses` | array of strings | As in `flamingo.top/1` |
| `functions` | array | The functions of either selection, below, in the order of `--sort`: `change` by default, the largest change of own share first, whichever way it went |
| `functions_in_either` | number | How many there are before any limit |

A row of `functions`:

| Field | Type | What it is |
| --- | --- | --- |
| `name`, `file`, `group`, `waiting_by_name` | | As in `flamingo.top/1`. A function of one profile is the function of the other that has its name and its file |
| `only` | string | `"before"` or `"after"`, for a function that only that profile has in its selection. Absent otherwise |
| `before`, `after` | object | `self`, `total`, `self_share`, `total_share` on that side. All zero on the side that does not have the function |
| `self_change`, `total_change` | number | The share after less the share before: `0.02` is two points more of the selection |
