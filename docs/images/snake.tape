# Draws menu.png and arguments.png: `task screenshots`, from the repository root.
Set Columns 100
Set Rows 38
Set FontSize 16
Set TypingSpeed 20ms
Set WaitTimeout 5s
Output .task/snake.txt
Env HOME ".task/home"
Env XDG_CACHE_HOME ".task/home"
Hide
Type ".task/snake"
Enter
Wait+Screen /shift.tab game/
Type '/level "Two Rooms"'
Enter
Type "/speed 20"
Enter
Type "hello from the console"
Enter
Sleep 2s
Show
Type "/"
Sleep 500ms
Screenshot docs/images/menu.png
Type "level "
Sleep 500ms
Down
Down
Sleep 500ms
Screenshot docs/images/arguments.png
