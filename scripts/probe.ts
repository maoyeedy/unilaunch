// Drive the built binary on a real pty and check what a person would see.
// Uses the tui-debug skill's pty driver, resolved from the install root.
// Usage: bun scripts/probe.ts [--bin <path>]; run `just build` first.

import { appendFileSync, existsSync, mkdtempSync, rmSync } from "node:fs"
import { homedir, tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { makeDemo } from "./capture/demo.ts"

const args = process.argv.slice(2)
const flag = args.indexOf("--bin")
const exe = process.platform === "win32" ? "unilaunch.exe" : "unilaunch"
const bin = resolve(flag >= 0 && args[flag + 1] ? args[flag + 1] : join("bin", exe))
const driver = join(homedir(), ".claude", "skills", "tui-kit", "skills", "tui-debug", "scripts", "pty.ts")
for (const [path, next] of [
  [bin, "just build"],
  [driver, "install the tui-kit skill"],
]) {
  if (!existsSync(path)) {
    console.error(`FAIL: not found: ${path}\nnext: ${next}`)
    process.exit(1)
  }
}
const { launchTui, resolveExecutable, sendKeys } = await import(pathToFileURL(driver).href)

const failures: string[] = []
function check(label: string, ok: boolean, screen: string): void {
  console.log(`${ok ? "ok" : "FAIL"}: ${label}`)
  if (ok) return
  failures.push(label)
  console.error(screen)
}

// The pty does not report colors, so each run says what the terminal looks like.
async function session(label: string, extra: Record<string, string>): Promise<void> {
  const cwd = mkdtempSync(join(tmpdir(), "unilaunch-probe-"))
  const env: Record<string, string | undefined> = { ...process.env, COLORTERM: "truecolor", ...extra }
  if (!("NO_COLOR" in extra)) delete env.NO_COLOR
  const tui = launchTui({ file: resolveExecutable(bin), args: [], cwd, env }, { rows: 40, cols: 120 })
  try {
    const has = (...texts: string[]) => (s: string) => texts.every((t) => s.includes(t))
    const loaded = await tui.waitFor(has("Launch", "Folder"), 30_000)
    const first = await tui.screen()
    check(`${label}: the first frame has the projects`, loaded && !first.includes("No projects yet"), first)
    if (!loaded) return

    // The faint attribute turns text darker on light Windows Terminal themes.
    check(`${label}: no faint text`, !/\x1b\[(?:[\d;]*;)?2m/.test(tui.raw()), first)

    for (const [keys, wait, texts] of [
      ["m", "Remove from Hub", ["Launch", "Solution", "Folder", "favorites"]],
      ["\x1bd", "stay on your disk", ["Remove", "Cancel"]],
      ["\x1ba", "Add project", ["Add", "Cancel"]],
      ["\x1b?", "Shortcuts", ["Solution", "Quit"]],
      ["\x1b2", "Modules", ["Version", "Projects"]],
    ] as [string, string, string[]][]) {
      // Escape needs its own pause, or it reads as Alt plus the next key.
      if (keys.startsWith("\x1b")) {
        await sendKeys(tui, "\x1b")
        await Bun.sleep(200)
      }
      await sendKeys(tui, keys.replace("\x1b", ""))
      const ok = await tui.waitFor(has(wait, ...texts), 5_000)
      check(`${label}: ${JSON.stringify(keys)} shows ${wait}`, ok, await tui.screen())
    }
    await sendKeys(tui, "q")
    check(`${label}: q quits`, (await tui.settle(500, 5_000)) === "exit", await tui.screen())
  } finally {
    tui.kill()
    rmSync(cwd, { recursive: true, force: true })
  }
}

// The picker draws under the prompt and leaves only the outcome. The stand-in
// for the unity CLI refuses to launch, so the outcome here is an error.
async function pickSession(): Promise<void> {
  const cwd = mkdtempSync(join(tmpdir(), "unilaunch-probe-"))
  const win = process.platform === "win32"
  const start = makeDemo(cwd)("pick", "#4c4f69,#eff1f5", bin, true)
  // The setup prepares the shell; add the command to it.
  appendFileSync(start, win ? 'unilaunch ar\r\n' : 'exec unilaunch ar\n')
  for (const [keys, outcome] of [["\x1b", ""], ["\x03", ""], ["\r", "could not open Pocket Kart"]]) {
    const label = `picker: ${JSON.stringify(keys)}`
    const tui = launchTui(
      { file: win ? resolveExecutable("cmd") : start, args: win ? ["/d", "/c", start.replaceAll("/", "\\")] : [], cwd, env: { COLORTERM: "truecolor" } },
      { rows: 24, cols: 100 },
    )
    try {
      check(`${label}: asks`, await tui.waitFor((s) => s.includes("3 of 9") && s.includes("esc cancel"), 30_000), await tui.screen())
      check(`${label}: stays out of the alternate screen`, !tui.raw().includes("\x1b[?1049h"), "")
      await sendKeys(tui, "\x1b[B")
      await Bun.sleep(200)
      await sendKeys(tui, keys)
      await tui.settle(500, 5_000)
      const left = (await tui.screen()).trim()
      check(`${label}: leaves only the outcome`, outcome ? left.includes(outcome) && left.split("\n").length === 1 : left === "", left)
    } finally {
      tui.kill()
    }
  }
  rmSync(cwd, { recursive: true, force: true })
}
await session("light", { TUI_COLORS: "#4c4f69,#eff1f5" })
await session("colors unknown", {})
await session("no color", { NO_COLOR: "1" })

await pickSession()

if (failures.length > 0) {
  console.error(`FAIL: ${failures.length} check(s) failed`)
  process.exit(1)
}
console.log("ok: probe passed")
process.exit(0)
