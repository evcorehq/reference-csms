# The demo of the README, recorded with VHS (https://github.com/charmbracelet/vhs):
#
#   vhs docs/demo.tape
#
# It needs reference-csms-tui in the PATH, and an engine and a reference
# CSMS at the addresses in OCPP_ENGINE_API_ADDRESS and
# OCPP_OPERATOR_API_ADDRESS, with the token in OCPP_ENGINE_API_TOKEN.
Output docs/demo.gif

Set Width 1280
Set Height 760
Set FontSize 15
Set Padding 12
Set Framerate 12
Set Theme { "background": "#0e141f", "foreground": "#d5dcea", "cursor": "#5fd7e0" }

Env COLORTERM "truecolor"

Hide
Type "clear; reference-csms-tui"
Enter
Sleep 3s
Show

# The Fleet screen, live.
Sleep 5s
Right
Sleep 1500ms

# The Station screen, then its conversation.
Enter
Sleep 3s
Type "3"
Sleep 3s

# A command.
Type ":"
Sleep 1s
Type@120ms "getc"
Sleep 1s
Enter
Sleep 1500ms
Enter
Sleep 500ms
Enter
Sleep 2500ms
Escape
Sleep 300ms
Escape
Sleep 300ms

# The Tokens screen, and a refused idTag.
Type "4"
Sleep 2s
Type "a"
Sleep 1500ms
Enter
Sleep 500ms
Enter
Sleep 2s

# A replay.
Type "1"
Sleep 700ms
Type@120ms "{{{{{{{{{{{{{{{{{{{{{{{{"
Sleep 700ms
Type "s"
Sleep 300ms
Space
Sleep 7s
