// Pure transform: Recipe -> VHS still-only .tape string.
import type { Recipe } from './recipes.ts'

export function buildTape(recipe: Recipe, opts: { start: string; outFile: string; scale: number }): string {
  const { scene, vhsTheme } = recipe
  const { scale } = opts
  const readyPattern = scene.readyPattern ?? 'Projects +[0-9]+'
  const isWin = process.platform === 'win32'
  const shell = isWin ? 'cmd' : 'bash'
  const cmd = isWin ? opts.start.replaceAll('/', '\\') : opts.start
  if (cmd.includes(' ')) throw new Error(`the temporary folder has a space in its path: ${cmd}`)

  const lines: string[] = [
    `# Generated from scripts/capture/recipes.ts (${recipe.name})`,
    `Set Shell "${shell}"`,
    `Set FontSize ${(scene.fontSize ?? 15) * scale}`,
    `Set Width ${scene.width * scale}`,
    `Set Height ${scene.height * scale}`,
    `Set Theme "${vhsTheme}"`,
    `Set Padding ${12 * scale}`,
    'Set CursorBlink false',
    'Set TypingSpeed 0ms',
    '',
    'Hide',
    'Wait+Screen />/',
    'Sleep 400ms',
    `Type ${JSON.stringify(scene.query ? (isWin ? `call ${cmd}` : `. ${cmd}`) : cmd)}`,
    'Enter',
    // The setup line names a folder of this computer, so it must not be in the picture.
    ...(scene.query ? ['Sleep 300ms', `Type "${isWin ? 'cls' : 'clear'}"`, 'Enter', 'Sleep 300ms', `Type ${JSON.stringify(`unilaunch ${scene.query}`)}`, 'Enter'] : []),
    `Wait+Screen /${readyPattern}/`,
    'Sleep 600ms',
  ]
  for (const action of scene.actions ?? []) {
    switch (action.kind) {
      case 'waitScreen':
        lines.push(`Wait+Screen /${action.pattern}/`)
        break
      case 'sleep':
        lines.push(`Sleep ${action.ms}ms`)
        break
      case 'type':
        lines.push(`Type ${JSON.stringify(action.text)}`)
        break
      case 'key':
        lines.push(action.count ? `${action.key} ${action.count}` : action.key)
        break
    }
  }
  lines.push('Show', 'Sleep 250ms', `Screenshot ${JSON.stringify(opts.outFile)}`, 'Hide')
  if (scene.closeModal) {
    lines.push('Escape', 'Sleep 250ms')
  }
  lines.push('Type "q"', 'Sleep 200ms', '')
  return lines.join('\n')
}
