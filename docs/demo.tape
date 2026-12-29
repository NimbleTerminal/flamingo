# Run from the repository root with: task record-demo
# Uses ntrecord (VHS-compatible .tape runner with native Kitty graphics support).
# The viewer draws on the GPU, so recording needs one.
Output dist/demo.gif
Output dist/demo.txt

Set Shell /bin/sh
Env ENV ""
Env PS1 "demo> "
Env COLORTERM "truecolor"
Env CLICOLOR_FORCE "1"
Set FontFamily "Go Mono"
Set FontSize 16
Set Columns 132
Set Rows 34
Set Theme "Catppuccin Mocha"
Set Padding 16
Set Margin 10
Set MarginFill "#0b0f17"
Set WindowBar Colorful
Set BorderRadius 10
Set Framerate 10
Set TypingSpeed 60ms
Set WaitTimeout 30s

# Launch the prebuilt viewer on the sample profile while hidden so no shell
# prompt appears.
Hide
Type@1ms "./flamingo testdata/chronon-slice.json"
Enter
Wait+Screen /q quit/
Sleep 800ms
Show

# 1. The overview: three threads of gofmt over 600 ms, coloured by the
#    package each was in.
Sleep 2s

# 2. Every group's colour, and then without the waiting.
Type "g"
Wait+Screen /go\/scanner/
Sleep 2.2s
Type "g"
Sleep 600ms
Type "w"
Sleep 1.8s
Type "w"
Sleep 600ms

# 3. The first thread's flame chart, and into the middle of it.
Enter
Wait+Screen /esc threads/
Sleep 1.8s
Type "+"
Sleep 1.2s
Type "+"
Sleep 1.2s
Screenshot dist/demo.png
Sleep 1.2s
Right
Sleep 1.2s

# 4. Where the printer was running: the rest is dimmed.
Type "/"
Sleep 500ms
Type "printer"
Sleep 600ms
Enter
Wait+Screen /of sampled time/
Sleep 2.4s

# 5. Back to the threads, at the same time, with the search still on.
Escape
Wait+Screen /enter open/
Sleep 2.4s
Type "0"
Sleep 1.8s

# 6. Mark the middle of the profile as a range, and add it up: the merged
#    flame graph of that stretch, and the same without the waiting.
Escape
Sleep 600ms
Type "+"
Sleep 600ms
Type "["
Type "]"
Sleep 600ms
Type "-"
Sleep 1.8s
Type "f"
Wait+Screen /enter zoom/
Sleep 2.4s
Type "w"
Wait+Screen /without waiting/
Sleep 2.4s
Screenshot dist/demo-merged.png

# 7. Its functions as a table, and one function's callers and callees.
Type "t"
Wait+Screen /s sort/
Sleep 2.4s
Down
Sleep 400ms
Down
Sleep 400ms
Type "c"
Wait+Screen /its callers/
Sleep 2.8s

Type "q"
Sleep 300ms
