import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const pub = join(__dirname, '../../public')
const manifest = JSON.parse(readFileSync(join(pub, 'manifest.webmanifest'), 'utf8')) as {
  id: string
  start_url: string
  display: string
  icons: Array<{ src: string; sizes: string; purpose: string }>
  shortcuts: Array<{ url: string }>
}

describe('web manifest', () => {
  it('lets a browser install the app', () => {
    expect(manifest.display).toBe('standalone')
    expect(manifest.id).toBe('/')
    expect(manifest.start_url).toBe('/')
    const sizes = manifest.icons.map((icon) => icon.sizes)
    expect(sizes).toEqual(expect.arrayContaining(['192x192', '512x512']))
    expect(manifest.icons.some((icon) => icon.purpose === 'maskable')).toBe(true)
  })
  it('points to icons that exist', () => {
    for (const icon of manifest.icons) expect(existsSync(join(pub, icon.src)), icon.src).toBe(true)
  })
  it('links the manifest and the touch icon from the page', () => {
    const page = readFileSync(join(__dirname, '../../index.html'), 'utf8')
    expect(page).toContain('rel="manifest" href="/manifest.webmanifest"')
    expect(page).toContain('rel="apple-touch-icon" href="/icons/apple-touch-icon.png"')
  })
})
