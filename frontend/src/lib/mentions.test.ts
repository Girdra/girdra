import { describe, expect, it } from 'vitest'
import { createMarkdownEditor, editorMarkdown } from '@/lib/markdownEditor'
import {
  commentMentions,
  filterMentionCandidates,
  mentionMarkdown,
  mentionQuery,
} from '@/lib/mentions'

describe('mentions', () => {
  it('writes a mention by id, with a readable name', () => {
    expect(mentionMarkdown('m-1', 'Camille [R]\n')).toBe('@[Camille R](member:m-1)')
    expect(
      commentMentions('Thanks @[Camille](member:m-1) and @[Nico](member:owner), @[C](member:m-1)'),
    ).toEqual(['m-1', 'owner'])
  })

  it('recognizes a search after an at sign that opens a word', () => {
    expect(mentionQuery('Hello @cam')).toBe('cam')
    expect(mentionQuery('@')).toBe('')
    expect(mentionQuery('nico@maison')).toBeNull()
    expect(mentionQuery('@camille ')).toBeNull()
  })

  it('offers the members with a word of the name that starts with the input, without accents', () => {
    const people = [
      { id: 'a', name: 'Léa Martin' },
      { id: 'b', name: 'Camille' },
    ]
    expect(filterMentionCandidates(people, 'lea').map((p) => p.id)).toEqual(['a'])
    expect(filterMentionCandidates(people, 'mar').map((p) => p.id)).toEqual(['a'])
    expect(filterMentionCandidates(people, '').map((p) => p.id)).toEqual(['a', 'b'])
  })

  it('keeps the mention as it is through the Markdown editor', () => {
    const markdown = 'For **you** @[Camille](member:m-1), thanks'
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
