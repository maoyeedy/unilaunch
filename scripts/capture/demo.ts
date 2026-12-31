// Made-up projects for screenshots: a `unity` stand-in on PATH, real folders
// for it to report, and a launcher script that starts unilaunch against them.

import { chmodSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

const win = process.platform === 'win32'
const day = 24 * 60

type Demo = {
  title: string
  dir?: string
  version: string
  pipeline?: string
  target?: string
  age: number // minutes
  repo?: string
  favorite?: boolean
  missing?: boolean
  running?: boolean
}

// One of each state a user meets: favorite, running, editor not installed,
// folder gone, unknown pipeline.
const PROJECTS: Demo[] = [
  { title: 'Night Market', version: '6000.3.27f1', pipeline: 'URP', target: 'StandaloneWindows64', age: 3 * 60, repo: 'night-market', favorite: true, running: true },
  { title: 'Pocket Kart', version: '6000.3.27f1', pipeline: 'URP', target: 'Android', age: 35, repo: 'pocket-kart', favorite: true },
  { title: 'Harbor', version: '7000.0.0b1', pipeline: 'HDRP', target: 'StandaloneWindows64', age: day, repo: 'harbor' },
  { title: 'paper-planes', version: '6000.3.27f1', pipeline: 'URP', target: 'WebGL', age: 2 * day, repo: 'paper-planes' },
  { title: 'Shader Tests', dir: 'work', version: '7000.0.0b1', pipeline: 'URP', target: 'StandaloneWindows64', age: 4 * day },
  { title: 'Museum VR', dir: 'work', version: '6000.3.5f1', pipeline: 'URP', target: 'Android', age: 9 * day, repo: 'museum-vr' },
  { title: 'Tower Prototype', version: '6000.3.5f1', target: 'StandaloneWindows64', age: 26 * day },
  { title: 'Winter Jam', version: '2022.3.62f3', pipeline: 'BUILT_IN', target: 'WebGL', age: 70 * day, missing: true },
  { title: 'First Platformer', version: '2021.3.45f1', pipeline: 'BUILT_IN', target: 'StandaloneWindows64', age: 800 * day },
]

const EDITORS = [
  { version: '7000.0.0b1', alias: '7.0.0b1', moduleNames: ['Web'] },
  { version: '6000.3.27f1', alias: '6.3.27f1', moduleNames: ['Android', 'Web'], default: true },
  { version: '6000.3.5f1', alias: '6.3.5f1', moduleNames: ['Android'] },
  { version: '2022.3.62f3', moduleNames: ['WebGL'] },
]

const envelope = (command: string, items: unknown[]) =>
  JSON.stringify({ success: true, command, data: { items }, errors: [], warnings: [] })

/** Writes the stand-in under dir and returns a function that makes the start script for one theme. */
export function makeDemo(dir: string): (name: string, colors: string, bin: string, setupOnly?: boolean) => string {
  const home = join(dir, 'home')
  const shim = join(dir, 'bin')
  mkdirSync(shim, { recursive: true })
  const path = (p: Demo) => join(home, p.dir ?? 'UnityProjects', p.title)
  const now = Date.now()

  for (const p of PROJECTS) {
    if (p.missing) continue
    mkdirSync(join(path(p), 'ProjectSettings'), { recursive: true })
    writeFileSync(join(path(p), 'ProjectSettings', 'ProjectVersion.txt'), `m_EditorVersion: ${p.version}\n`)
    writeFileSync(join(path(p), `${p.title}.slnx`), '')
  }
  const answers: Record<string, string> = {
    projects: envelope('projects', PROJECTS.map((p) => ({
      title: p.title,
      path: path(p),
      version: p.version,
      architecture: 'x86_64',
      lastModified: now - p.age * 60_000,
      isFavorite: p.favorite ?? false,
      missing: p.missing ?? false,
      renderPipeline: p.pipeline ?? 'Unknown',
      buildTarget: p.target,
      ...(p.repo ? { vcsProvider: 'github', organizationName: 'example', repositoryName: p.repo } : {}),
    }))),
    editors: envelope('editors', EDITORS.map((e) => ({
      architecture: 'x86_64',
      installed: true,
      default: false,
      location: win
        ? `C:\\Program Files\\Unity\\Hub\\Editor\\${e.version}\\Editor\\Unity.exe`
        : `/opt/Unity/Hub/Editor/${e.version}/Editor/Unity`,
      modules: e.moduleNames.join(', '),
      ...e,
    }))),
    running: envelope('editors', PROJECTS.filter((p) => p.running).map((p) => ({ projectPath: path(p), version: p.version, pid: 4242 }))),
  }
  for (const [name, json] of Object.entries(answers)) writeFileSync(join(shim, `${name}.json`), json)

  // Anything that would change Hub fails, so a stray key in a scene is harmless.
  if (win) {
    writeFileSync(join(shim, 'unity.cmd'), [
      '@echo off',
      'if "%~1 %~2"=="projects --all" (type "%~dp0projects.json" & exit /b 0)',
      'if "%~1 %~2"=="editors -i" (type "%~dp0editors.json" & exit /b 0)',
      'if "%~1 %~2"=="editors running" (type "%~dp0running.json" & exit /b 0)',
      'exit /b 1',
      '',
    ].join('\r\n'))
  } else {
    writeFileSync(join(shim, 'unity'), [
      '#!/bin/sh',
      'here=$(dirname "$0")',
      'case "$1 $2" in',
      '  "projects --all") cat "$here/projects.json" ;;',
      '  "editors -i") cat "$here/editors.json" ;;',
      '  "editors running") cat "$here/running.json" ;;',
      '  *) exit 1 ;;',
      'esac',
      '',
    ].join('\n'))
    chmodSync(join(shim, 'unity'), 0o755)
  }

  return (name, colors, bin, setupOnly) => startScript(dir, name, colors, bin, { shim, home }, setupOnly)
}

/** A script that starts bin with the theme's colors, and with the stand-in when demo is given. With setupOnly it only prepares the shell, so that `unilaunch` can be typed. */
export function startScript(dir: string, name: string, colors: string, bin: string, demo?: { shim: string; home: string }, setupOnly = false): string {
  // VHS inherits NO_COLOR, and its terminal does not report its colors.
  const file = join(dir, win ? `${name}.cmd` : `${name}.sh`)
  const lines = win
    ? ['@echo off', 'set NO_COLOR=', `set "TUI_COLORS=${colors}"`,
        ...(demo ? [`set "PATH=${demo.shim};%PATH%"`, `set "USERPROFILE=${demo.home}"`] : []), setupOnly ? `set "PATH=${dirname(bin)};%PATH%"` : `"${bin}"`]
    : ['#!/bin/sh', 'unset NO_COLOR', `export TUI_COLORS='${colors}'`,
        ...(demo ? [`export PATH="${demo.shim}:$PATH"`, `export HOME="${demo.home}"`] : []), setupOnly ? `export PATH="${dirname(bin)}:$PATH"` : `exec "${bin}"`]
  writeFileSync(file, lines.join(win ? '\r\n' : '\n') + '\n')
  if (!win) chmodSync(file, 0o755)
  return file
}
