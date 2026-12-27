Output demo/sync.gif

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
Type "birdcp sync list"
Enter
Sleep 2s
Ctrl+G
Sleep 400ms
Type "rm notes/todo.md"
Enter
Sleep 2500ms
Ctrl+G
Sleep 400ms
Type "cat notes/todo.md"
Enter
Sleep 1500ms
Type "birdcp sync restore notes/todo.md"
Enter
Sleep 2500ms
Type "y"
Enter
Sleep 3s
Ctrl+G
Sleep 400ms
Type "cat notes/todo.md"
Enter
Sleep 4s
