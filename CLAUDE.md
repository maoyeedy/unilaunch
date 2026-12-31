# unilaunch

Terminal UI launcher for Unity projects built on the official `unity` CLI, in
Go 1.27 with Bubble Tea v2 (`charm.land/bubbletea/v2`) and Lip Gloss v2
(`charm.land/lipgloss/v2`). Member of `bubbletea-farm`.

## Product & Scope

- Treat `unity` on `PATH` as a hard prerequisite: check before raw mode or the
  alternate screen, print `core.MissingCLIHelp` (install link + OS install
  commands) to stderr, and exit non-zero if missing.
- The point: see your projects and launch one without starting Unity Hub. unilaunch replaces
  neither Hub nor the `unity` CLI. Installing editors and modules is done in Hub, or by an agent
  with the CLI. `docs/ROADMAP.md` has what may come and what will not.
- Scope: `open`, `add`, `pin`/`unpin` (Hub's favorites), `close`, `remove` from Hub, open the
  `.slnx`/`.sln`, open the folder. The Editors tab only shows what is installed and which projects
  use it (`editors -i`); it is a nice-to-have, so do not grow it.
- Out of scope: installing, removing or configuring editors and modules, release notes, creating or
  upgrading projects, disk size (`projects size`), cache cleaning (`projects clean`), build
  pipelines, version control.
- Lean details: `Launch` (or what Enter does instead), `Folder`, `Solution`, plus `Close editor` when running, and
  only facts the row does not show (path, target platform, repository, a missing editor). No favorite or remove
  buttons, badges, changeset or project architecture; architecture is shown for editors only, and only when they differ.

## Architecture Invariants

- Never read or write Unity Hub internals (`hub.db`, `projects-v1.json`, Windows
  Registry); all Unity state and mutations go through `unity` subprocess calls.
- Always invoke `unity` with `--json --no-banner --non-interactive --no-pager
  --no-color` (exact order after command args). Parse with unknown fields
  ignored and missing/null fields defaulted. List is bare `unity projects
  --all`; there is no `projects list`. `pin`/`unpin` take a glob, so
  `Client.SetPinned` rejects empty paths and glob metacharacters (`*?[]`)
  before spawning.
- `internal/core` has no Bubble Tea/Lip Gloss dependencies: process runner,
  tolerant JSON parsing, filtering, sorting, formatting, disk inspection, and
  concurrent `Load` live there. `internal/text` owns sanitization and paths; `internal/ui` is a
  copy of the farm's design kit and owns the look; `internal/tui` owns Bubble Tea state and
  screens. `bubbles/table` and `list` have no per-cell colours and no mouse, so the lists are
  drawn with `ui.Table`.
- Never block `Update` on subprocess or disk work; use `tea.Cmd` and marshal
  results as messages. Preload the workspace before entering the TUI so frame 1
  never flashes an empty/loading state; keep last-known-good rows when a
  refresh fails.
- Windows process spawning sets `HideWindow` + `CREATE_NO_WINDOW` so no console
  flashes over the TUI; use `Cmd.WaitDelay` so grandchildren holding pipes
  cannot hang a call.

## TUI Contracts

- Read the farm's `reference/design.md`, then `DESIGN.md`, before changing anything the user sees.
- `internal/ui` is a copy of the farm's design kit (`kit/ui` in the farm) and knows nothing about
  Unity; change the kit there and run `just ui-kit` in the farm. A colour or a raw escape outside
  `internal/ui/theme.go` is a bug.
- A user action is one entry in `internal/tui/commands.go`. Do not bind a key, name a button or
  write a hint anywhere else.
- Draw through `ui.Frame`. Anything clickable is a `Zone`; click handling looks the position up in
  the same frame, so there are no hit rectangles to keep in sync.
- The first frame waits up to 150 ms for the terminal's colours (OSC 10/11 through Bubble Tea);
  never paint a guess first. The pty driver and VHS do not answer, so they set `TUI_COLORS`.
- Text fields use Bubbles `textinput` with the terminal's real cursor, which input methods need to
  place their window.
- Never block `Update` or `View` on disk or a subprocess. `HasSolution` is filled during the load.
- `Esc` undoes one step: menu or dialog, editor's project list, search. `Ctrl+C`/`Ctrl+Q` always
  quit, `q` quits outside text fields. Removing defaults to Cancel.
- Sanitize stored, remote and pasted text before drawing (`internal/text`), and measure in cells
  (`ui.Width`).
- Refuse the full-screen TUI when stdin or stdout is redirected; point to `--no-tui` or `--json`. The
  picker of `unilaunch <name>` needs stdin and stderr only.

## Commands

- `just check` is the gate: build, vet, tests. After changing Go source, run `just install`.
- `just probe` drives the built binary on a pty. `just capture` takes VHS screenshots
  (`--list`, `--scene`, `--theme`, `--out`).
- `just hub fields` lists every field the CLI reports and marks the ones unilaunch does not read;
  `just hub words <regex>` searches Hub's own wording; `just hub window` saves a picture of the open
  Hub window. Use them instead of asking for screenshots. They are for development: the app itself
  never reads Hub's files.
- `just capture` shows made-up projects from `scripts/capture/demo.ts`; `--live` shows your own.
  `just readme-shots` regenerates `docs/assets/` from the made-up ones. Never put `--live` pictures there.
- `go test ./internal/tui -update` rewrites the golden frames. Read the diff.
- A visual change is not done until you have looked at a light and a dark screenshot.
- Keep Go sources ASCII-only; write glyphs as escapes.

## Pitfalls

- `encoding/json` in Go 1.27 runs on the v2 engine with v1 semantics:
  unknown fields ignored, envelope fields case-insensitive, null/missing
  tolerated. Keep `Project.LastModified` a `*int64` so JSON outputs `null`.
- Under `NO_COLOR` use `colorprofile.ASCII`. `NoTTY` also drops bold and reverse, which hides the
  selection.
- `explorer.exe` exits with 1 on success; start it without waiting for its result.
- `Client.SetPinned` must never pass an empty or glob pattern: an empty pattern
  pins every registered project in Unity Hub.
- `unity version --json` is a key/value table, not the envelope; list parsers
  expect the standard `{success,command,data,errors,warnings}` envelope.
- `editors running` returns both `instances` and `items`; prefer `items` when
  it is an array. Running correlation is by normalized project path; installed
  editor matching is case-insensitive version string equality.
