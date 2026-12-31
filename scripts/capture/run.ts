// Reusable VHS screenshot driver for unilaunch.
// Run via: just capture [--list] [--scene name[,name]] [--theme latte|mocha|all] [--out dir] [--bin path]

import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { expandRecipes, SCENES, type ThemeName } from './recipes.ts'
import { makeDemo, startScript } from './demo.ts'
import { buildTape } from './tape.ts'

function defaultBin(): string {
  const exe = process.platform === 'win32' ? 'unilaunch.exe' : 'unilaunch'
  const local = resolve('bin', exe)
  return existsSync(local) ? local : exe
}

function printHelp(): void {
  console.log(`Usage: bun scripts/capture/run.ts [options]

Options:
  --list                       List available scenes and themes
  --scene <name[,name]>        Capture only named scene(s) (repeatable)
  --theme <latte|mocha|all>    Terminal palette for VHS (default: all)
  --live                       Your own projects instead of the made-up ones
  --scale <1|2>                Picture size (default: 1)
  --out <dir>                  Output directory (default: ./captures)
  --bin <path>                 Executable to launch (default: ./bin/unilaunch)
  --help                       Show this help`)
}

function parseArgs(argv: string[]) {
  const scenes: string[] = []
  let theme: ThemeName | 'all' = 'all'
  let outDir = resolve('captures')
  let bin = defaultBin()
  let list = false
  let live = false
  let scale = 1
  let help = false

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i]
    switch (arg) {
      case '--help':
      case '-h':
        help = true
        break
      case '--list':
        list = true
        break
      case '--live':
        live = true
        break
      case '--scale': {
        scale = Number(argv[++i])
        if (scale !== 1 && scale !== 2) throw new Error('--scale must be 1 or 2')
        break
      }
      case '--scene': {
        const val = argv[++i]
        if (!val) throw new Error('--scene requires a scene name (see --list)')
        for (const s of val.split(',').map((x) => x.trim()).filter(Boolean)) scenes.push(s)
        break
      }
      case '--theme': {
        const val = argv[++i]
        if (val !== 'latte' && val !== 'mocha' && val !== 'all') {
          throw new Error(`invalid --theme "${val ?? ''}" (expected latte, mocha, or all)`)
        }
        theme = val
        break
      }
      case '--out': {
        const val = argv[++i]
        if (!val) throw new Error('--out requires a directory path')
        outDir = resolve(val)
        break
      }
      case '--bin': {
        const val = argv[++i]
        if (!val) throw new Error('--bin requires an executable name or path')
        bin = val
        break
      }
      default:
        throw new Error(`unknown option "${arg}" (try --help)`)
    }
  }
  return { scenes, theme, outDir, bin, list, help, live, scale }
}

function ensureVhs(): void {
  const res = spawnSync('vhs', ['--version'], { stdio: 'pipe', windowsHide: true })
  if (res.error || res.status !== 0) {
    console.error('error: vhs not found on PATH')
    console.error('next: install Charm VHS v2 (scoop install vhs ffmpeg | brew install vhs ffmpeg)')
    process.exit(1)
  }
}

function main(): void {
  let opts: ReturnType<typeof parseArgs>
  try {
    opts = parseArgs(process.argv.slice(2))
  } catch (err) {
    console.error(`error: ${(err as Error).message}`)
    process.exit(2)
  }
  if (opts.help) {
    printHelp()
    return
  }
  if (opts.list) {
    for (const s of SCENES) {
      console.log(`${s.name.padEnd(16)} ${s.width}x${s.height}  ${s.description}`)
    }
    console.log('\nthemes: latte, mocha, all')
    return
  }
  const unknown = opts.scenes.filter((name) => !SCENES.some((s) => s.name === name))
  if (unknown.length > 0) {
    console.error(`error: unknown scene(s): ${unknown.join(', ')}`)
    console.error('next: run with --list to see available scenes')
    process.exit(2)
  }
  const recipes = expandRecipes(opts.scenes, opts.theme)
  if (recipes.length === 0) {
    console.error('error: no recipes matched')
    process.exit(2)
  }
  ensureVhs()
  mkdirSync(opts.outDir, { recursive: true })
  const tempDir = mkdtempSync(join(tmpdir(), 'unilaunch-vhs-'))
  const bin = existsSync(opts.bin) ? resolve(opts.bin) : opts.bin
  const demo = opts.live ? undefined : makeDemo(tempDir)
  let failed = 0
  try {
    for (const recipe of recipes) {
      const outFile = join(opts.outDir, `${recipe.name}.png`)
      const tapePath = join(tempDir, `${recipe.name}.tape`)
      const start = demo
        ? demo(recipe.theme, recipe.colors, bin, Boolean(recipe.scene.query))
        : startScript(tempDir, recipe.theme, recipe.colors, bin, undefined, Boolean(recipe.scene.query))
      writeFileSync(tapePath, buildTape(recipe, { start, outFile, scale: opts.scale }), 'utf8')
      const validate = spawnSync('vhs', ['validate', tapePath], {
        cwd: process.cwd(),
        stdio: 'pipe',
        windowsHide: true,
        encoding: 'utf8',
      })
      if (validate.status !== 0) {
        failed++
        console.error(`FAIL validate ${recipe.name}: ${(validate.stderr || validate.stdout).trim()}`)
        continue
      }
      const run = spawnSync('vhs', [tapePath], {
        cwd: process.cwd(),
        stdio: 'pipe',
        windowsHide: true,
        encoding: 'utf8',
      })
      if (run.status !== 0) {
        failed++
        console.error(`FAIL capture ${recipe.name}: ${(run.stderr || run.stdout).trim()}`)
        continue
      }
      console.log(`ok: ${outFile}`)
    }
  } finally {
    rmSync(tempDir, { recursive: true, force: true })
  }
  if (failed > 0) {
    console.error(`error: ${failed} of ${recipes.length} capture(s) failed`)
    process.exit(1)
  }
}

main()
