# Regenerate with: vhs docs/social-preview.tape   (needs /tmp/shrike-demo/adder from docs/demo-cli.tape)
# GitHub social preview: 1280x640, the start-up screen once it has loaded.
Output "/tmp/shrike-social.gif"

Set Shell "bash"
Set FontSize 15
Set Width 1280
Set Height 640
Set Padding 0
Set Margin 0
Set Theme "Catppuccin Mocha"

Hide
Type "cd /tmp/shrike-demo/adder && clear && shrike"
Enter
Sleep 4.5s
Show
Sleep 1300ms
Screenshot docs/social-preview.png
Sleep 200ms
Hide
Type "q"
