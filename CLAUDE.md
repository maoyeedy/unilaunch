# unilaunch

Shows your Unity projects and launches one without starting Unity Hub, through the official `unity` CLI. Go with Bubble Tea v2.

## Scope

- It replaces neither Hub nor the CLI. In: launch, folder, solution, add, favorites, close an editor, remove from Hub.
- Out: installing or configuring editors and modules, creating or upgrading projects, disk size, caches, builds, version control. `docs/ROADMAP.md` has what may come.
- The Editors tab shows what is installed and which projects use it. It is a nice-to-have: do not grow it.
- Details have only facts the row does not show, and only the buttons `Launch` (or what Enter does instead), `Folder`, `Solution` and `Close editor`. No favorite or remove button, badge, changeset or project architecture.

## Rules

- Never read or write Hub's own files (`hub.db`, `projects-v1.json`, the registry). All Unity state goes through `unity`, called by `core.Client`, which adds the flags and the time limit.
- `unity projects pin` takes a glob, and an empty one pins every project. Paths go through `Client.SetPinned`, which refuses both.
- `internal/core` has no Bubble Tea or Lip Gloss. `internal/text` cleans text from outside, `internal/ui` is the copied design kit, `internal/tui` has state and screens.
- An action is one entry in `internal/tui/commands.go`. Do not bind a key, name a button or write a hint anywhere else.
- Load before the first frame, so it is never empty, and keep the last rows when a refresh fails.
- A program started on Windows gets `HideWindow` and `CREATE_NO_WINDOW`, or a console flashes over the screen.

## Changing what the user sees

- Read `DESIGN.md` first.
- `go test ./internal/tui -update` rewrites the golden frames. Read the diff.
- `just capture` takes screenshots of made-up projects (`--list`, `--scene`, `--theme`, `--out`), `--live` of your own. Look at a light and a dark one before you call the change done.
- `just readme-shots` regenerates `docs/assets/`. Never put `--live` pictures there.
- `just hub words <regex>` searches Hub's wording, `just hub fields` lists what the CLI reports, `just hub window` takes a picture of the open Hub. Use them instead of asking for screenshots. The app itself never reads Hub's files.

## Commands

- `just check` is the gate. `just probe` drives the built program in a terminal. After changing Go source, run `just install`.
- `master` takes only pull requests, squash merged, once the Linux and Windows checks pass. Auto-merge is off: wait with `gh pr checks --watch`.
- Go sources stay ASCII; write glyphs as escapes.

## Pitfalls

- `unity version --json` is a key/value table. Every other command has the `{success,command,data,errors,warnings}` envelope.
- `editors running` returns `instances` and `items`: prefer `items` when it is an array. Match running editors by normalized project path, installed ones by version without case.
- `Project.LastModified` stays a `*int64`, so a missing value is `null` in `--json`.
- `explorer.exe` exits with 1 on success: start it without waiting.
- A test that leaves a child process running passes, but `go test` then fails on Windows, because it cannot delete the test program.
