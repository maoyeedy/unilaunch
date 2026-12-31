// Declarative screenshot catalog for unilaunch components and states.
// latte and mocha select the terminal's palette; the app follows the terminal.

export type ThemeName = 'latte' | 'mocha'

export const THEME_PALETTES: Record<ThemeName, { vhs: string; colors: string }> = {
  latte: { vhs: 'Catppuccin Latte', colors: '#4c4f69,#eff1f5' },
  mocha: { vhs: 'Catppuccin Mocha', colors: '#cdd6f4,#1e1e2e' },
}

export type Action =
  | { kind: 'waitScreen'; pattern: string }
  | { kind: 'sleep'; ms: number }
  | { kind: 'type'; text: string }
  | { kind: 'key'; key: string; count?: number }

export type Scene = {
  name: string
  description: string
  width: number
  height: number
  fontSize?: number
  readyPattern?: string
  query?: string // what follows unilaunch on the command line
  actions?: Action[]
  closeModal?: boolean
}

export type Recipe = {
  name: string
  scene: Scene
  theme: ThemeName
  vhsTheme: string
  colors: string
}

const ready = 'Projects +[0-9]+'
const open = (keys: string, wait: string): Action[] => [
  { kind: 'type', text: keys },
  { kind: 'waitScreen', pattern: wait },
  { kind: 'sleep', ms: 350 },
]
const wide = { width: 1440, height: 760, fontSize: 15, readyPattern: ready }

export const SCENES: Scene[] = [
  { name: 'main', description: 'List with details beside it (100+ columns)', ...wide, actions: open('j', 'example.pocket') },
  { name: 'narrow', description: 'Details below the list', ...wide, width: 780, height: 560, actions: open('j', 'example.pocket') },
  { name: 'pick', description: 'Several projects match a name', ...wide, width: 900, height: 200, query: 'ar', readyPattern: 'esc cancel' },
  { name: 'editors', description: 'Editors tab', ...wide, actions: open('2', 'Modules') },
  { name: 'not-installed', description: 'Editor version is not installed', ...wide, actions: open('jjjjjjjj', 'not installed') },
  { name: 'search', description: 'Typing in the search field', ...wide, actions: open('/uni', ' of ') },
  { name: 'menu', description: 'Actions for a project', ...wide, actions: open('jm', 'favorites'), closeModal: true },
  { name: 'add', description: 'Add project dialog', ...wide, actions: open('a', 'Cancel'), closeModal: true },
  { name: 'remove', description: 'Remove confirmation', ...wide, actions: open('d', 'stay on your disk'), closeModal: true },
  { name: 'help', description: 'Shortcuts', ...wide, actions: open('?', 'Shortcuts'), closeModal: true },
  {
    name: 'too-small',
    description: 'Notice below 40x20',
    width: 420,
    height: 220,
    fontSize: 15,
    readyPattern: 'too small',
  },
]
export function expandRecipes(
  sceneFilter?: string[],
  themeFilter: ThemeName | 'all' = 'all',
): Recipe[] {
  const themes: ThemeName[] = themeFilter === 'all' ? ['latte', 'mocha'] : [themeFilter]
  const scenes = sceneFilter?.length
    ? SCENES.filter((s) => sceneFilter.includes(s.name))
    : SCENES

  const recipes: Recipe[] = []
  for (const scene of scenes) {
    for (const theme of themes) {
      recipes.push({
        name: `${scene.name}-${theme}`,
        scene,
        theme,
        vhsTheme: THEME_PALETTES[theme].vhs,
        colors: THEME_PALETTES[theme].colors,
      })
    }
  }
  return recipes
}
