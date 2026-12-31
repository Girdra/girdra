import { describe, expect, it } from 'vitest'
import { createMarkdownEditor, editorMarkdown } from '@/lib/markdownEditor'
import {
  commentMentions,
  filterMentionCandidates,
  mentionMarkdown,
  mentionQuery,
} from '@/lib/mentions'

describe('mentions', () => {
  it('écrit une mention par identifiant, avec un nom lisible', () => {
    expect(mentionMarkdown('m-1', 'Camille [R]\n')).toBe('@[Camille R](member:m-1)')
    expect(
      commentMentions('Merci @[Camille](member:m-1) et @[Nico](member:owner), @[C](member:m-1)'),
    ).toEqual(['m-1', 'owner'])
  })

  it('reconnaît une recherche après un arobase qui ouvre un mot', () => {
    expect(mentionQuery('Bonjour @cam')).toBe('cam')
    expect(mentionQuery('@')).toBe('')
    expect(mentionQuery('nico@maison')).toBeNull()
    expect(mentionQuery('@camille ')).toBeNull()
  })

  it('propose les membres dont un mot du nom commence par la saisie, sans accents', () => {
    const people = [
      { id: 'a', name: 'Léa Martin' },
      { id: 'b', name: 'Camille' },
    ]
    expect(filterMentionCandidates(people, 'lea').map((p) => p.id)).toEqual(['a'])
    expect(filterMentionCandidates(people, 'mar').map((p) => p.id)).toEqual(['a'])
    expect(filterMentionCandidates(people, '').map((p) => p.id)).toEqual(['a', 'b'])
  })

  it('garde la mention telle quelle à travers l’éditeur markdown', () => {
    const markdown = 'Pour **toi** @[Camille](member:m-1), merci'
    const editor = createMarkdownEditor(markdown)
    expect(editorMarkdown(editor)).toBe(markdown)
    let mentions = 0
    editor.state.doc.descendants((node) => {
      if (node.type.name === 'mention') mentions += 1
    })
    expect(mentions).toBe(1)
    editor.destroy()
  })
})
