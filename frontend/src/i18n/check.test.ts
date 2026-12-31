import { describe, expect, it } from 'vitest'
import { checkUses, compareLanguages, readSource } from '../../scripts/check-i18n.mjs'

const component = (template: string, script = '') =>
  readSource(
    'A.vue',
    `<script setup lang="ts">\n${script}\n</script>\n<template>${template}</template>`,
  )

describe('interface text check', () => {
  it.each([
    ['a text', '<p>Save</p>'],
    ['a label', '<button aria-label="Close" />'],
    ['a bound label', "<button :aria-label=\"open ? 'Close' : 'Open'\" />"],
    ['an interpolation', '<p>{{ `Hello ${name}` }}</p>'],
  ])('refuses %s written in a template', (_, template) => {
    expect(component(template).problems.join()).toContain('hard-coded text')
  })

  it('refuses a text written in a script, unless a comment explains it', () => {
    expect(readSource('a.ts', "const a = 'Could not save'").problems).toHaveLength(1)
    expect(readSource('a.ts', "const a = 'Could not save' // i18n-ignore").problems).toEqual([])
  })

  it('accepts names, identifiers and technical errors', () => {
    const { problems } = component(
      '<p class="ds-body">GitHub</p><input placeholder="https://girdra.example" />',
      "throw new Error('No provider')",
    )
    expect(problems).toEqual([])
  })

  it('refuses a computed key, which would hide unused messages', () => {
    expect(readSource('a.ts', 't(`status.${kind}`)').problems).toHaveLength(1)
  })

  it('finds unknown and unused messages, and wrong variables', () => {
    const { uses } = component(
      '<p>{{ t(\'list.delete\', { title }) }}</p><MessageText message="gone" />',
    )
    expect(checkUses(uses, { 'list.delete': 'Delete {name}', 'list.old': 'Old' })).toEqual([
      'A.vue:4 list.delete expects { name } but receives { title }',
      'A.vue:4 unknown message: gone',
      'en.json: unused message: list.old',
    ])
  })

  it('compares a language with English', () => {
    const english = { a: 'A {name}', b: 'B', c: 'C' }
    expect(compareLanguages(english, { a: 'X', b: 'Y', d: 'Z' })).toEqual({
      missing: ['c'],
      problems: ['a does not have the variables of the English message', 'unknown message: d'],
    })
  })
})
