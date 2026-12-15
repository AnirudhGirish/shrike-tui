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
Type "cd /tmp/shrike-demo/adder && clear && shrike"
Enter
Sleep 2s
Show
Sleep 2s

# simulate, then look at the waveforms
Type "s"
Sleep 4s
Type "3"
Sleep 1.5s
Type "lllll"
Sleep 1s
Type "+"
Sleep 2s

# schematic of the selected module
Type "2"
Sleep 500ms
Type "d"
Sleep 5s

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
