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

describe('registre des raccourcis', () => {
  it('donne un identifiant et une combinaison uniques à chaque raccourci', () => {
    const ids = SHORTCUTS.map((shortcut) => shortcut.id)
    expect(new Set(ids).size).toBe(ids.length)
    const combos = SHORTCUTS.map((shortcut) => shortcutText(shortcut.id, false))
    expect(new Set(combos).size).toBe(combos.length)
  })

  it('couvre les raccourcis annoncés', () => {
    const texts = SHORTCUTS.map((shortcut) => shortcutText(shortcut.id, true))
    for (const expected of [
      '⌘K',
      'N',
      'G puis I',
      'F2',
      '⌘D',
      '⌘L',
      '⌘⇧N',
      '⌫',
      'Échap',
      '↑',
      '↓',
      '↵',
    ])
      expect(texts, expected).toContain(expected)
  })

  it('réserve les combinaisons actives en saisie à ⌘ / Ctrl', () => {
    for (const shortcut of SHORTCUTS.filter((entry) => entry.typing))
      expect(
        shortcut.chords.every((chord) => chord.mod),
        shortcut.id,
      ).toBe(true)
  })
})

describe('matchesChord', () => {
  const chord = (value: Chord) => value
  it('compare la touche sans tenir compte de la casse', () => {
    expect(matchesChord(key({ key: 'N' }), chord({ key: 'n' }))).toBe(true) // verrouillage des majuscules
    expect(matchesChord(key({ key: 'n' }), chord({ key: 'n' }))).toBe(true)
    expect(matchesChord(key({ key: 'N', shiftKey: true }), chord({ key: 'n', shift: true }))).toBe(
      true,
    )
  })

  it('distingue ⌘ / Ctrl, Alt et la touche seule', () => {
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

  it('accepte « ? » avec ou sans Maj (clavier AZERTY)', () => {
    expect(matchesChord(key({ key: '?', shiftKey: true }), chord({ key: '?' }))).toBe(true)
    expect(matchesChord(key({ key: '?' }), chord({ key: '?' }))).toBe(true)
  })
})

describe('affichage', () => {
  it('écrit ⌘ sur Mac et Ctrl ailleurs', () => {
    expect(formatChord({ key: 'k', mod: true }, true)).toBe('⌘K')
    expect(formatChord({ key: 'k', mod: true }, false)).toBe('Ctrl+K')
    expect(formatChord({ key: 'n', mod: true, shift: true }, false)).toBe('Ctrl+Maj+N')
    expect(shortcutText('go-inbox')).toBe('G puis I')
    expect(shortcutText('item.archive', false)).toBe('⌫')
  })
})

describe('contexte', () => {
  it('reconnaît les champs de saisie', () => {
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

  it('détecte une fenêtre ouverte', () => {
    const root = document.createElement('div')
    expect(hasOpenDialog(root)).toBe(false)
    root.innerHTML = '<div role="dialog" data-state="open"></div>'
    expect(hasOpenDialog(root)).toBe(true)
    root.innerHTML = '<div role="dialog" data-state="closed"></div>'
    expect(hasOpenDialog(root)).toBe(false)
  })
})

describe('séquences', () => {
  const sequences = SHORTCUTS.filter((shortcut) => shortcut.chords.length === 2)
  it('déclenche « G » puis « I », et pas la seconde touche seule', () => {
    let now = 1000
    const tracker = createSequenceTracker(() => now, 1000)
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
    expect(tracker.feed(key({ key: 'g' }), sequences)).toBe('pending')
    now += 300
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBe('go-inbox')
  })

  it('abandonne la séquence après le délai ou sur une autre touche', () => {
    let now = 0
    const tracker = createSequenceTracker(() => now, 1000)
    tracker.feed(key({ key: 'g' }), sequences)
    now += 1500
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
    tracker.feed(key({ key: 'g' }), sequences)
    expect(tracker.feed(key({ key: 'x' }), sequences)).toBeNull()
    expect(tracker.feed(key({ key: 'i' }), sequences)).toBeNull()
  })

  it('distingue les deux séquences en « G »', () => {
    const tracker = createSequenceTracker(() => 0)
    tracker.feed(key({ key: 'g' }), sequences)
    expect(tracker.feed(key({ key: 'h' }), sequences)).toBe('go-home')
  })
})
