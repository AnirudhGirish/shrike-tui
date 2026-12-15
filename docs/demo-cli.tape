# Regenerate with: vhs docs/demo-cli.tape
# Needs: shrike on PATH, the open-source tools, Go Configure, and a Shrike Lite plugged in.
Output docs/demo-cli.gif

Set Shell "bash"
Set FontSize 15
Set Width 1280
Set Height 760
Set Padding 18
Set Theme "Catppuccin Mocha"
Set TypingSpeed 40ms
Set WindowBar Colorful

Hide
Type "export PS1='\[\e[1;35m\]~/fpga \[\e[1;36m\]$\[\e[0m\] '; rm -rf /tmp/shrike-demo && mkdir -p /tmp/shrike-demo && cd /tmp/shrike-demo && shrike init blinky --template blink >/dev/null && clear"
Enter
Sleep 1s
Show

# 1. scaffold a project
Type "shrike init adder --board shrike-lite --template adder"
Sleep 400ms
Enter
Sleep 3s

# 2. simulate: testbench result + waveforms
Type "clear; cd adder && shrike sim --cols 64 --signals a,b,cin,sum,cout 2>/dev/null"
Sleep 400ms
Enter
Sleep 7s

# 3. build the blink design with Go Configure (place & route wait skipped)
Type "clear; cd ../blinky && shrike build 2>&1 | tail -8"
Sleep 400ms
Enter
Sleep 3s
Hide
Sleep 52s
Show
Sleep 4s

# 4. flash the SRAM bitstream to the board
Type "shrike flash"
Sleep 400ms
Enter
Sleep 9s
