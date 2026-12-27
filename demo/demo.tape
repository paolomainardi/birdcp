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
Type "birdcp -r photos desktop: laptop:"
Enter
Sleep 5500ms

Ctrl+L
Type "echo 'Gate B12, 18:40' | pbcopy"
Enter
Sleep 400ms
Type "birdcp clip desktop:"
Enter
Sleep 1500ms
Ctrl+G
Sleep 400ms
Type "wl-paste"
Enter
Sleep 2500ms
Ctrl+L
Ctrl+G

Ctrl+L
Type "birdcp sync notes desktop:"
Enter
Sleep 1500ms
Ctrl+G
Sleep 400ms
Type "birdcp sync accept"
Enter
Sleep 1800ms
Type "y"
Enter
Sleep 4s
Type "echo 'buy milk' > notes/todo.md"
Enter
Sleep 3s
Ctrl+G
Sleep 400ms
Type "cat notes/todo.md"
Enter
Sleep 4s
