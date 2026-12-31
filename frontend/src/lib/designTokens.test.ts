/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const css = readFileSync(resolve(process.cwd(), 'src/style.css'), 'utf8')

function block(selector: string): string {
  const start = css.indexOf(`\n${selector} {`)
  expect(start, `bloc ${selector}`).toBeGreaterThan(-1)
  return css.slice(start, css.indexOf('\n}', start))
}

function tokens(selector: string): Record<string, string> {
  const result: Record<string, string> = {}
  for (const [, name, value] of block(selector).matchAll(
    /--color-([a-z0-9-]+):\s*(#[0-9A-Fa-f]{6});/g,
  ))
    result[name as string] = (value as string).toUpperCase()
  return result
}

const light = tokens(':root')
const dark = tokens('.dark')

function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = [1, 3, 5]
    .map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)]
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

const hues = ['brand', 'blue', 'cyan', 'green', 'amber', 'orange', 'red', 'pink', 'slate']

/** [premier plan, arrière-plan, ratio minimal WCAG 2.2 AA] */
const pairs: Array<[string, string, number]> = [
  // texte (1.4.3) : 4,5:1
  ['text-primary', 'bg-surface', 4.5],
  ['text-primary', 'bg-app', 4.5],
  ['text-primary', 'bg-hover', 4.5],
  ['text-primary', 'bg-selected', 4.5],
  ['text-secondary', 'bg-surface', 4.5],
  ['text-secondary', 'bg-app', 4.5],
  ['text-secondary', 'bg-subtle', 4.5],
  ['text-secondary', 'bg-hover', 4.5],
  ['text-tertiary', 'bg-surface', 4.5],
  ['text-tertiary', 'bg-app', 4.5],
  ['text-brand', 'bg-surface', 4.5],
  ['text-brand', 'bg-selected', 4.5],
  ['text-on-brand', 'bg-brand', 4.5],
  ['text-on-brand', 'bg-brand-hover', 4.5],
  ['text-on-brand', 'bg-danger', 4.5],
  ['text-inverse', 'bg-inverse', 4.5],
  ['text-danger', 'bg-surface', 4.5],
  ['text-danger', 'bg-danger-subtle', 4.5],
  ['text-success', 'bg-surface', 4.5],
  ['text-success', 'bg-success-subtle', 4.5],
  ['text-warning', 'bg-surface', 4.5],
  ['text-warning', 'bg-warning-subtle', 4.5],
  ['text-info', 'bg-surface', 4.5],
  ['text-info', 'bg-info-subtle', 4.5],
  ...hues.map((hue): [string, string, number] => [`label-${hue}-fg`, `label-${hue}-bg`, 4.5]),
  // bordures de champ et focus (1.4.11) : 3:1
  ['border-input', 'bg-surface', 3],
  ['border-input', 'bg-app', 3],
  ['border-input', 'bg-subtle', 3],
  ['border-focus', 'bg-surface', 3],
  ['border-focus', 'bg-app', 3],
]

describe('jetons de design', () => {
  it('définit les mêmes jetons en clair et en sombre', () => {
    expect(Object.keys(dark).sort()).toEqual(Object.keys(light).sort())
    expect(Object.keys(light).length).toBeGreaterThan(60)
  })

  it.each(['light', 'dark'] as const)('respecte les contrastes WCAG AA en mode %s', (mode) => {
    const set = mode === 'light' ? light : dark
    const ratio = (fg: string, bg: string) => contrast(set[fg] as string, set[bg] as string)
    const failures = pairs
      .filter(([fg, bg, min]) => ratio(fg, bg) < min)
      .map(([fg, bg, min]) => `${fg} sur ${bg}: ${ratio(fg, bg).toFixed(2)} < ${min}`)
    expect(failures).toEqual([])
  })

  it('n’écrit des couleurs brutes que dans les blocs de jetons', () => {
    const outside = css
      .replace(block(':root'), '')
      .replace(block('.dark'), '')
      .replace(/\/\*[\s\S]*?\*\//g, '')
    expect(outside).not.toMatch(/#[0-9A-Fa-f]{3,8}\b/)
    expect(outside).not.toMatch(/\b(?:oklch|hsl|hsla|rgba?)\((?!var\(--shadow-rgb\))/)
  })

  it('fait pointer chaque alias et utilitaire vers un jeton existant', () => {
    const names = new Set(Object.keys(light))
    const referenced = [...css.matchAll(/var\(--color-([a-z0-9-]+)\)/g)].map((m) => m[1] as string)
    // les noms d'utilitaires (--color-app, --color-tag-blue…) sont eux-mêmes déclarés dans @theme
    const declared = new Set(
      [...css.matchAll(/^\s*--color-([a-z0-9-]+):/gm)].map((m) => m[1] as string),
    )
    const unknown = referenced.filter((name) => !names.has(name) && !declared.has(name))
    expect(unknown).toEqual([])
  })

  it('expose les alias shadcn-vue attendus par les composants', () => {
    for (const alias of [
      'background',
      'foreground',
      'card',
      'popover',
      'primary',
      'secondary',
      'muted',
      'accent',
      'destructive',
      'border',
      'input',
      'ring',
      'sidebar',
    ])
      expect(css).toContain(`--${alias}:`)
  })
})
