Output demo/demo.gif

Set Shell bash
Set FontSize 22
Set Width 1080
Set Height 780
Set Padding 24
Set BorderRadius 14
Set Margin 0
Set WindowBar Colorful
Set Theme "Catppuccin Mocha"
Set TypingSpeed 55ms
Set Framerate 25

Hide
Type "bash /root/demo.sh"
Enter
Sleep 2s
Show

Sleep 500ms
Type "birdcp -r photos desktop:"
Enter
Sleep 5500ms
Type "birdcp sync notes desktop:"
Enter
Sleep 2500ms

Ctrl+G
Sleep 500ms
Type "birdcp sync accept"
Enter
Sleep 2s
Type "y"
Enter
Sleep 5s

Type "echo 'buy milk' > notes/todo.md"
Enter
Sleep 3500ms

Ctrl+G
Sleep 500ms
Type "cat notes/todo.md"
Enter
Sleep 5s
