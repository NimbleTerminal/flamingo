# AGENTS.md

Project rules and architectural invariants for agents and humans working on
`flamingo` (`nimbleterminal.dev/flamingo`).

## Core Principles

1. **The screen never presents a guess as a measurement.**
   Where waiting is inferred from function names the group is always called
   `waiting (by name)` (`profile.WaitingName`). It is `off CPU` only of a
   profile that measured which threads were on a CPU
   (`profile.Profile.CPUMeasured`, `Grouping.Measured`), and then it is the
   time that was measured, not the names. Where a thread was not
   sampled the picture is empty: `profile.Cover` leaves a hole between two
   samples that are too far apart and never draws across it.
   A file that says how much and not when is untimed
   (`profile.Profile.Measures`): no time axis is made up for it, and its
   weights are written as time only when the file's unit is one of time
   (`ui.amount`).
   A merged screen has no time across and never looks as if it had: its
   title says what was added up, of which threads and what range, how much
   time was sampled, and whether waiting is left out
   (`ui.mergedSubject`).
2. **The core knows no GPU and no terminal.**
   `internal/ffprofile` and `internal/profile` are plain Go, tested with
   plain tests. `internal/view` knows the picture and nothing of profiles.
   `internal/ui` joins them. Keep a new computation on a profile in
   `internal/profile`, with a property test.
3. **Nothing of profiles goes into ntspanmap.**
   The engine has no domain: flamingo projects its bars and boxes onto the
   engine's spans (`ui.OverviewSpans`, `ui.FlameSpans`). If the engine needs
   a change, raise it there; do not work around it here by reaching into it.
   A `Map` takes its spans once, so `view.Scene.SetSpans` makes a new one
   for every picture.
4. **A cell is in a colour the legend has.**
   The engine adds the colours of the groups in a cell. The spans are made
   for each view with one layer to a column of a row (`ui.sampler`), so a
   column that holds several groups is drawn in one's colour, not their sum.
   Do not hand the engine bars or boxes as they are.
   Two profiles compared are coloured by change in fixed steps that are
   each in the legend (`ui.diffBins`), never by a shade between two: a
   column that holds several boxes is drawn as the largest change in it.
5. **Names from a file are untrusted text.**
   A function's or a thread's name is the profiled program's and is written
   to a terminal. Every reader replaces control characters with
   `profile.CleanName` (`TestReadTakesControlCharactersOutOfNames`), and `view.Compose` cuts a
   label to its cells by the screen's own widths (`FuzzFitted`).
6. **A file that cannot be shown is one line in the shell.**
   `cmd/flamingo` reads the profile and builds the model before the screen
   is taken over. Every refusal of a reader wraps its `ErrFormat` and names
   what was found (each has a `FuzzRead`; `formats.Refused`). A reader does
   not guess at a version or shape it does not know, and the format is told
   from the bytes, never from the file's name.
7. **GPU tests are tagged, and only CI's Macs have a GPU.**
   Tests that need a device are behind the `webgpu` build tag and never run
   with `-race`. `task ci` runs everything else, and CI's macOS job runs
   `task test-gpu` after it; the Linux job has no GPU. Run `task test-gpu`
   yourself before any change to `internal/view/scene.go`,
   `internal/ui/paint.go`, `sample.go` or the render loop in `model.go`.
8. **Pure Go & WASM portability.**
   Everything builds with `GOWORK=off` and `CGO_ENABLED=0`, natively and for
   `GOOS=js GOARCH=wasm`. The search line is `ntconsole`'s editor: the
   Bubbles text input brings in a clipboard module that does not build for
   a browser, so keep it out. The browser build must take a profile from
   the page, start without a GPU and say so (`scripts/smoke-site.mjs`).
9. **Fixtures hold nothing of a real machine.**
   A real capture names the host, the user and the command line it was
   recorded with. Real captures live only in the git-ignored
   `testdata/local/`. `internal/tools/slice` cuts the committed fixture and
   replaces those fields (`TestTheFixturesNameNoRealHostOrUser`).
10. **MIT licensing and third-party notices.**
    Every Go file is MIT-licensed (`LICENSE.txt`) and carries
    `// SPDX-License-Identifier: MIT`. Run `task notices` whenever
    dependencies or browser runtime assets change; `task check` verifies
    `THIRD_PARTY_NOTICES.md` is up to date.

## Layout

| Path | What it holds |
| --- | --- |
| `cmd/flamingo/` | The program: reads the file (`open_native.go`), or takes it from the page (`open_js.go`), and runs the model through booba |
| `internal/ffprofile/` | The reader of Firefox Profiler JSON |
| `internal/pprof/`, `internal/folded/` | The readers of pprof, with its own decoder of that one message, and of folded stacks. Both give a profile with no times: `profile.Profile.Measures`. `pprof/pproftest` writes small pprof profiles for tests |
| `internal/formats/` | Tells which format a file is from its bytes, and reads it |
| `internal/report/` | A selection added up with no screen: the table as text or JSON (`docs/top-json.md`) and folded stacks. `cmd/flamingo/headless.go` prints them, and the program's export writes them |
| `internal/units/` | Weights written for people: time, bytes, numbers |
| `internal/profile/` | The model, `Cover`, groups, flame boxes, overview bars, search, and a selection's time added up: `Weigh`, the merged tree and its inverse, the function table, callers and callees. No GPU |
| `internal/view/` | The window of time, the GPU scene, `Rows`, `Labels`, `Compose`. `window.go` and `scene.go` are adapted from ntspanmap's example viewer |
| `internal/ui/` | The Bubble Tea model: the overview and a flame chart, the selection (`range.go`), the merged screens (`merged.go`), a profile with no times (`untimed.go`), two compared (`compare.go`), the export, the paint, the column sampler, the legend, the search line |
| `internal/tools/slice/` | Cuts a scrubbed fixture out of a real capture |
| `internal/tools/notices/` | Writes `THIRD_PARTY_NOTICES.md` |
| `testdata/` | `small.json`, written by hand, and `chronon-slice.json`, cut from a real capture. `local/` is ignored |
| `web/`, `scripts/` | The browser page, and its checks. Only `index.html`, `site.css` and `site.js` are tracked |
| `docs/` | The demo's tape and recording, the schema of `top --json`, and `later.md`: what is not built, and how it would fit |
| `GUIDE.md` | The guide: from a profile to reading the two screens |

ntspanmap is used from a checkout beside this one (`replace` in `go.mod`),
until it has a release to require. CI checks out the revision named in
`.github/workflows/ci.yml`, `pages.yml` and `gpu.yml`: move all three when
flamingo needs a newer one.

CI runs on Linux, and then on macOS once Linux has passed: Macs are the
scarce runners. Which Macs is the repository or organization variable
`MACOS_RUNNER` (`nomac`, say); with none set it is GitHub's `macos-latest`.

The macOS job ends with `task test-gpu`, whose first line names the adapter
it drew on. The `GPU tests` workflow runs the same task when someone starts
it by hand, on the runner they name (or the one `MACOS_RUNNER` names): it is
how to learn what a kind of runner draws on before CI is sent there.

## Commands

```sh
task ci               # everything CI runs: format, modules, lint, vet, tests, the browser page, notices, build, fuzz
task test-gpu         # every test on the default adapter
task run              # flamingo in this terminal, on the sample
task serve-wasm-site  # the browser page at http://127.0.0.1:8000/
task record-demo      # re-record docs/media/demo.gif
```
