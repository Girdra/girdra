import { describe, expect, it } from 'vitest'
import {
  SHORTCUTS,
  createSequenceTracker,
  formatChord,
  hasOpenDialog,
  isTypingTarget,
  matchesChord,
  shortcutText,
  type Chord,
} from './shortcuts'

const key = (init: KeyboardEventInit & { key: string }) => new KeyboardEvent('keydown', init)

describe('registry of shortcuts', () => {
  it('gives each shortcut a unique id and a unique combination', () => {
    const ids = SHORTCUTS.map((shortcut) => shortcut.id)
    expect(new Set(ids).size).toBe(ids.length)
    const combos = SHORTCUTS.map((shortcut) => shortcutText(shortcut.id, false))
    expect(new Set(combos).size).toBe(combos.length)
  })

  it('covers the announced shortcuts', () => {
    const texts = SHORTCUTS.map((shortcut) => shortcutText(shortcut.id, true))
    for (const expected of [
      '⌘K',
      'N',
      'G then I',
      'F2',
      '⌘D',
      '⌘L',
      '⌘⇧N',
      '⌫',
      'Esc',
      '↑',
      '↓',
      '↵',
    ])
      expect(texts, expected).toContain(expected)
  })

  it('keeps the combinations active while typing for ⌘ / Ctrl', () => {
    for (const shortcut of SHORTCUTS.filter((entry) => entry.typing))
      expect(
        shortcut.chords.every((chord) => chord.mod),
        shortcut.id,
      ).toBe(true)
  })
})

describe('matchesChord', () => {
  const chord = (value: Chord) => value
  it('compares the key whatever its case', () => {
    expect(matchesChord(key({ key: 'N' }), chord({ key: 'n' }))).toBe(true) // caps lock
    expect(matchesChord(key({ key: 'n' }), chord({ key: 'n' }))).toBe(true)
    expect(matchesChord(key({ key: 'N', shiftKey: true }), chord({ key: 'n', shift: true }))).toBe(
      true,
    )
  })

  it('tells ⌘ / Ctrl, Alt and the key alone apart', () => {
    expect(matchesChord(key({ key: 'k', ctrlKey: true }), chord({ key: 'k', mod: true }))).toBe(
      true,
    )
    expect(matchesChord(key({ key: 'k', metaKey: true }), chord({ key: 'k', mod: true }))).toBe(
      true,
    )
    expect(matchesChord(key({ key: 'k' }), chord({ key: 'k', mod: true }))).toBe(false)
    expect(matchesChord(key({ key: 'k', ctrlKey: true }), chord({ key: 'k' }))).toBe(false)
    expect(matchesChord(key({ key: 'k', altKey: true }), chord({ key: 'k' }))).toBe(false)
  })

  it('accepts “?” with or without Shift (AZERTY keyboard)', () => {
    expect(matchesChord(key({ key: '?', shiftKey: true }), chord({ key: '?' }))).toBe(true)
    expect(matchesChord(key({ key: '?' }), chord({ key: '?' }))).toBe(true)
  })
})

describe('affichage', () => {
  it('writes ⌘ on Mac and Ctrl elsewhere', () => {
    expect(formatChord({ key: 'k', mod: true }, true)).toBe('⌘K')
    expect(formatChord({ key: 'k', mod: true }, false)).toBe('Ctrl+K')
    expect(formatChord({ key: 'n', mod: true, shift: true }, false)).toBe('Ctrl+Shift+N')
    expect(shortcutText('go-inbox')).toBe('G then I')
    expect(shortcutText('item.archive', false)).toBe('⌫')
  })
})

describe('contexte', () => {
  it('recognizes the input fields', () => {
    const input = document.createElement('input')
    const area = document.createElement('div')
    area.setAttribute('contenteditable', 'true')
    Object.defineProperty(area, 'isContentEditable', { value: true })
    const combo = document.createElement('div')
    combo.setAttribute('role', 'combobox')
    expect([input, area, combo].map(isTypingTarget)).toEqual([true, true, true])
    expect(isTypingTarget(document.createElement('button'))).toBe(false)
    expect(isTypingTarget(null)).toBe(false)
  })

  it('detects an open dialog', () => {
    const root = document.createElement('div')
    expect(hasOpenDialog(root)).toBe(false)
    root.innerHTML = '<div role="dialog" data-state="open"></div>'
    expect(hasOpenDialog(root)).toBe(true)
    root.innerHTML = '<div role="dialog" data-state="closed"></div>'
    expect(hasOpenDialog(root)).toBe(false)
  })
})

describe('sequences', () => {
  const sequences = SHORTCUTS.filter((shortcut) => shortcut.chords.length === 2)
  it('triggers “G” then “I”, and not the second key alone', () => {
    let now = 1000
    const tracker = createSequenceTracker(() => now, 1000)
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
    expect(tracker.feed(key({ key: 'g' }), sequences)).toBe('pending')
    now += 300
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBe('go-inbox')
  })

  it('drops the sequence after the delay or on another key', () => {
    let now = 0
    const tracker = createSequenceTracker(() => now, 1000)
    tracker.feed(key({ key: 'g' }), sequences)
    now += 1500
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
    tracker.feed(key({ key: 'g' }), sequences)
    expect(tracker.feed(key({ key: 'x' }), sequences)).toBeNull()
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
  })

  it('tells the two “G” sequences apart', () => {
    const tracker = createSequenceTracker(() => 0)
    tracker.feed(key({ key: 'g' }), sequences)
    expect(tracker.feed(key({ key: 'h' }), sequences)).toBe('go-home')
  })
})
