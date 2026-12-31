// Compare unilaunch with the Unity Hub and CLI installed on this machine, so
// nobody has to send screenshots. Reads only; development use only.
//
// Usage: bun scripts/hub.ts fields            what the CLI reports, and what unilaunch does not read
//        bun scripts/hub.ts words <regex>     Hub's own English wording, by key or text
//        bun scripts/hub.ts window [file]     picture of the open Hub window (Windows)

import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'

function fail(what: string, next: string): never {
  console.error(`error: ${what}\nnext: ${next}`)
  process.exit(1)
}

function pwsh(...args: string[]): string {
  const r = spawnSync('pwsh', ['-NoProfile', ...args], { encoding: 'utf8', windowsHide: true })
  if (r.error || r.status !== 0) fail((r.stderr || String(r.error)).trim(), 'open Unity Hub and try again')
  return r.stdout.trim()
}

// --- fields --------------------------------------------------------------------

function tags(struct: string): Set<string> {
  const src = readFileSync(join(import.meta.dir, '../internal/core/types.go'), 'utf8')
  const body = src.match(new RegExp(`type ${struct} struct \\{([\\s\\S]*?)\\n\\}`))?.[1] ?? ''
  return new Set([...body.matchAll(/json:"(\w+)"/g)].map((m) => m[1]))
}

function fields(): void {
  const common = ['--json', '--no-banner', '--non-interactive', '--no-pager', '--no-color']
  for (const [struct, args] of [
    ['Project', ['projects', '--all']],
    ['Editor', ['editors', '-i']],
    ['RunningEditor', ['editors', 'running']],
  ] as [string, string[]][]) {
    const r = spawnSync('unity', [...args, ...common], { encoding: 'utf8', windowsHide: true })
    if (r.error || r.status !== 0) fail(`unity ${args.join(' ')} failed`, 'check that `unity` is on PATH')
    const data = JSON.parse(r.stdout).data
    const items: Record<string, unknown>[] = Array.isArray(data) ? data : (data.items ?? [])
    const read = tags(struct)
    console.log(`\n${struct}  (unity ${args.join(' ')}, ${items.length} items)`)
    if (items.length === 0) continue
    const seen = new Map<string, unknown[]>()
    for (const it of items) for (const [k, v] of Object.entries(it)) seen.set(k, [...(seen.get(k) ?? []), v])
    for (const [k, values] of [...seen].sort(([a], [b]) => a.localeCompare(b))) {
      const type = [...new Set(values.map((v) => (v === null ? 'null' : Array.isArray(v) ? 'array' : typeof v)))].join('|')
      const kinds = [...new Set(values.map((v) => JSON.stringify(v)))]
      const show = kinds.length <= 6 ? kinds.join(' ') : `${kinds.length} different, e.g. ${kinds[0]}`
      console.log(`  ${read.has(k) ? ' ' : '-'} ${k.padEnd(28)} ${type.padEnd(8)} ${`${values.length}/${items.length}`.padEnd(6)} ${show.slice(0, 90)}`)
    }
    const absent = [...read].filter((k) => !seen.has(k))
    if (absent.length) console.log(`  ! read by unilaunch but not reported: ${absent.join(', ')}`)
  }
  console.log('\n- not read by unilaunch')
}

// --- words ---------------------------------------------------------------------

function hubExe(): string {
  const dirs = [join(process.env.ProgramFiles ?? 'C:/Program Files', 'Unity Hub')]
  if (process.platform === 'win32') {
    const store = pwsh('-Command', '(Get-AppxPackage UnityTechnologies.UnityHub).InstallLocation')
    if (store) dirs.unshift(join(store, 'app'))
  } else {
    dirs.unshift('/Applications/Unity Hub.app/Contents/MacOS', '/opt/unityhub')
  }
  for (const d of dirs) for (const f of ['Unity Hub.exe', 'Unity Hub', 'unityhub']) if (existsSync(join(d, f))) return join(d, f)
  return fail('Unity Hub not found', 'install Unity Hub 4 or newer')
}

// Hub 4 keeps its translations in the program as plain JSON objects.
function words(pattern: string): void {
  const rx = new RegExp(pattern, 'i')
  const bytes = readFileSync(hubExe())
  const hay = bytes.toString('latin1')
  const line = /\n +"([A-Z][A-Z0-9_]+(?:_one|_other)?)": ("(?:[^"\\\n]|\\.)*")/g
  let total = 0
  const found = new Set<string>()
  for (const [, key, raw] of hay.matchAll(line)) {
    total++
    const text = JSON.parse(Buffer.from(raw, 'latin1').toString('utf8')) as string
    if (rx.test(key) || rx.test(text)) found.add(`${key.padEnd(44)} ${text.replaceAll('\n', ' ')}`)
  }
  if (total === 0) fail('no wording found in this Unity Hub', 'this reads Hub 4; older versions keep it in app.asar')
  for (const s of [...found].sort()) console.log(s)
  console.error(`${found.size} of ${total}`)
}

// --- window --------------------------------------------------------------------

function windowShot(file: string): void {
  if (process.platform !== 'win32') fail('window works on Windows only', 'take the screenshot by hand')
  console.log(`ok: ${pwsh('-File', join(import.meta.dir, 'hub-window.ps1'), '-Out', resolve(file))}`)
}

const [cmd, arg] = process.argv.slice(2)
if (cmd === 'fields') fields()
else if (cmd === 'words' && arg) words(arg)
else if (cmd === 'window') windowShot(arg ?? 'captures/hub.png')
else fail(`usage: hub.ts fields | words <regex> | window [file]`, 'just hub fields')
