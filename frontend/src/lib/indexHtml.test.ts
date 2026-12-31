import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const read = (path: string) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8')

describe('index.html', () => {
  const html = read('../../index.html')

  it('contains no inline script, forbidden by the CSP script-src self', () => {
    const inline = [...html.matchAll(/<script(?![^>]*\bsrc=)[^>]*>/g)]
    expect(inline).toEqual([])
    expect(html).toContain('<script src="/theme-init.js"></script>')
  })

  it('applies the dark theme before the first render', () => {
    const script = read('../../public/theme-init.js')
    expect(script).toContain("localStorage.getItem('theme')")
    expect(script).toContain("classList.add('dark')")
  })

  it('leaves the zoom available (WCAG 1.4.4)', () => {
    expect(html).not.toMatch(/user-scalable\s*=\s*no|maximum-scale/)
  })

  it('no longer describes purchases and quotes, out of scope', () => {
    expect(html).not.toMatch(/achats|devis/i)
  })
})
