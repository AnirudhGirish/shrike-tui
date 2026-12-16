# Regenerate with: vhs docs/demo-tui.tape   (run docs/demo-cli.tape first: it creates /tmp/shrike-demo/adder)
Output docs/demo-tui.gif

Set Shell "bash"
Set FontSize 14
Set Width 1280
Set Height 760
Set Padding 12
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful

Hide
Type "cd /tmp/shrike-demo/adder && clear"
Enter
Sleep 500ms
Show
# the start-up screen plays while the project and tools load, then waits for Enter
Type "shrike"
Enter
Sleep 4.5s
Enter
Sleep 1.5s

# workspace: walk down into Modules, open one, preview its source
Type "jjjjjj"
Sleep 800ms
Type "k"
Sleep 500ms
Enter
Sleep 1.5s
Type "v"
Sleep 2s
Escape
Sleep 500ms

# simulate, then look at the waveforms: jump between cout's changes and
# drop markers A, B, C on them, then filter by name
Type "s"
Sleep 4s
Type "3"
Sleep 1.5s
Type "j"
Sleep 600ms
Type "]"
Sleep 1s
Type "m"
Sleep 800ms
Type "]"
Sleep 800ms
Type "m"
Sleep 800ms
Type "]"
Sleep 800ms
Type "m"
Sleep 1.5s
Screenshot docs/screenshot-waveforms.png
Type "/"
Sleep 400ms
Type "c"
Sleep 1.5s
Enter
Sleep 300ms
Type "/"
Escape
Sleep 800ms
Type ","
Sleep 2s
Escape
Sleep 500ms

# schematic: the full adder as a box-and-wire diagram, then as text
Type "2"
Sleep 500ms
Type "kk"
Sleep 500ms
Type "d"
Sleep 4s
Screenshot docs/screenshot-schematic.png
Sleep 1s
Type "t"
Sleep 3s
Type "tt"
Sleep 300ms
Type "j"
Sleep 300ms
Type "d"
Sleep 3s

# environment checks
Type "5"
Sleep 3s

# help overlay
Type "?"
Sleep 3s
Type "?"
Sleep 500ms

# build from the TUI (skip the ~45 s place & route wait)
Type "1"
Sleep 500ms
Type "b"
Sleep 5s
Hide
Sleep 48s
Show
Sleep 4s
Type "q"
Sleep 500ms
