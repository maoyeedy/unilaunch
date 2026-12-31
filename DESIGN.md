# Design

What is particular to unilaunch. The look, layout and wording shared by the farm apps are in the
farm's `reference/design.md` (`../../reference/design.md` from here); read that first.

## Where things are

| What | Where |
| --- | --- |
| Colour roles and parts | `internal/ui`, a copy of the farm's design kit (`kit/ui`) |
| Commands: name, key, footer word | `internal/tui/commands.go`. Keys, buttons, menu, footer and help all read it |
| Positions | `layout()` in `internal/tui/view.go` |

A change to `kit/ui` reaches every app, including this one, with `just ui-kit` in the farm.

## Layout

- The details sit beside the list from 100 columns, below it when narrower. It is the same panel
  with the same buttons, never a separate dialog.
- The buttons are the three ways to open a project. The menu has every action, each with its key.
- A Unity project in the folder list of `Add project` has a tag, because most folders are not one.
- The first button and the footer name what Enter does to the selected project: `Launch`, `Switch to`
  when it is open in Unity, `Install editor` when its editor version is missing. Installing is Unity
  Hub's job: the button opens Hub's own page for that version.
- Launching leaves the list open. The project shows `Starting` until Unity runs, and cannot be
  launched twice meanwhile.
- `unilaunch <name>` is the quick way: it launches the only match, or asks in a few lines under the
  prompt, then ends. The picker draws on stderr, leaves nothing behind, and exits with 130 when
  cancelled, like `fzf`. It is our own because Charm's `huh` has no columns, needs `/` to filter and
  does not cancel on `esc`.
- The list loads again without a sign when the user comes back to the terminal, so there is no
  Refresh button. For a minute after that it notices an editor that closes, because Unity's process
  ends some seconds after its window. `r` stays for terminals that do not report focus.
- Enter on a project whose folder is missing asks whether to remove it from Hub, with Cancel as the
  default. Command Palette's Projects for Unity does the same.

## Wording

- **Look the word up in Unity Hub first**: `just hub words <regex>` searches the wording of the
  installed Hub. Use its word, in the form that is clear without its surroundings. Hub's column says
  `Platform`, but its tooltip says "target platform", so the details say `Target platform`: `Platform`
  alone reads as the computer you are on. For the same reason it is `Editor version`, not `Version`,
  in the list of projects.
- Values use Hub's spelling too: `Windows 64-bit`, not `StandaloneWindows64`; `Built-in`, not
  `BUILT_IN`; `Unity 6.3 (6000.3.27f1)`. They live in `internal/core/names.go`.
- The three ways to open a project are one word each: `Launch`, `Folder`, `Solution`. The menu item
  that takes a project off the list is `Remove from Hub...`, because the files stay.

## Checking a change

`just check` runs the goldens and colour tests, `just probe` drives the binary with known, unknown
and no colours, `just capture` takes the light and dark pictures to look at.
