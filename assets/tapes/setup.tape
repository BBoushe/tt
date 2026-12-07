# Shared setup: a throwaway HOME so recordings never touch your real ~/.tt.
Set Shell bash
Set FontSize 22
Set Padding 28
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 55ms
Hide
Type "go build -o /tmp/tt-demo-bin/tt ../.. && export HOME=$(mktemp -d /tmp/ttdemo.XXXX) PATH=/tmp/tt-demo-bin:$PATH PS1='\[\e[38;5;245m\]❯\[\e[0m\] ' && clear" Enter
Sleep 4s
Show
