import { Node, mergeAttributes, type JSONContent } from '@tiptap/core'
import { watchEffect } from 'vue'
import { initials } from '@/lib/people'

/**
 * “@” mentions in comments. A mention is written in markdown as `@[Name](member:ID)`: the name
 * keeps the text readable from the API, MCP or an export, the id (member record, or `owner` for the
 * owner) is used to notify the person. On display, the name and the picture come from the members,
 * to follow a change of name; the written name is the fallback.
 */
export type MentionCandidate = { id: string; name: string; picture?: string }

const MENTION_SOURCE = String.raw`@\[([^\]\n]*)\]\(member:([A-Za-z0-9_-]{1,128})\)`
const MENTION_AT_START = new RegExp(`^${MENTION_SOURCE}`)
const MENTION_ANYWHERE = new RegExp(MENTION_SOURCE)

/** Name written in the markdown: no bracket or line break, so that the syntax is not broken. */
const writtenName = (name: string) =>
  name
    .replace(/[[\]\n\r]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim() || 'member'

/** Markdown of a mention. */
export const mentionMarkdown = (id: string, name: string) => `@[${writtenName(name)}](member:${id})`

/** Ids mentioned by a comment, once each, in order of appearance. */
export function commentMentions(markdown: string): string[] {
  const ids: string[] = []
  for (const match of markdown.matchAll(new RegExp(MENTION_SOURCE, 'g'))) {
    const id = match[2]!
    if (!ids.includes(id)) ids.push(id)
  }
  return ids
}

/**
 * Search running after an “@”: the text typed from the at sign to the cursor, or `null` outside a
 * mention. The at sign must start a word (start of a line or after a space), so that nothing
 * happens in the middle of an email address.
 */
export function mentionQuery(textBeforeCursor: string): string | null {
  const match = /(?:^|[\s(])@([^\s@[\]()]{0,40})$/.exec(textBeforeCursor)
  return match ? match[1]! : null
}

const fold = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()

/**
 * Members suggested for a search: a word of the name starts with the typed text (ignoring accents).
 */
export function filterMentionCandidates(
  candidates: readonly MentionCandidate[],
  query: string,
  limit = 8,
): MentionCandidate[] {
  const wanted = fold(query.trim())
  return candidates
    .filter(
      (candidate) =>
        !wanted ||
        fold(candidate.name)
          .split(/[\s'’-]+/)
          .some((word) => word.startsWith(wanted)) ||
        fold(candidate.name).startsWith(wanted),
    )
    .slice(0, limit)
}

type MentionDirectory = () => readonly MentionCandidate[]
let directory: MentionDirectory = () => []

/**
 * Source of the names and pictures shown in mentions (the members). Read in a reactive effect: a
 * mention rendered before the members are loaded updates itself.
 */
export function setMentionDirectory(source: MentionDirectory) {
  directory = source
}

function renderChip(dom: HTMLElement, id: string, writtenLabel: string) {
  const person = directory().find((candidate) => candidate.id === id)
  const name = person?.name || writtenLabel
  dom.replaceChildren()
  const avatar = document.createElement('span')
  avatar.className = 'mention-avatar'
  avatar.setAttribute('aria-hidden', 'true')
  if (person?.picture) {
    const image = document.createElement('img')
    image.src = person.picture
    image.alt = ''
    image.referrerPolicy = 'no-referrer'
    avatar.append(image)
  } else {
    avatar.textContent = initials(name)
  }
  const label = document.createElement('span')
  label.textContent = `@${name}`
  dom.append(avatar, label)
}

/** “mention” node of the markdown editor: `@[Name](member:ID)`, shown as avatar + name. */
export const Mention = Node.create({
  name: 'mention',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: false,

  addAttributes() {
    return {
      id: { default: '', parseHTML: (element) => element.getAttribute('data-member-id') ?? '' },
      label: { default: '', parseHTML: (element) => element.getAttribute('data-label') ?? '' },
    }
  },

  parseHTML() {
    return [{ tag: 'span[data-mention]' }]
  },

  renderHTML({ node, HTMLAttributes }) {
    return [
      'span',
      mergeAttributes(HTMLAttributes, {
        'data-mention': '',
        'data-member-id': node.attrs.id,
        'data-label': node.attrs.label,
        class: 'mention',
      }),
      `@${node.attrs.label}`,
    ]
  },

  renderText({ node }) {
    return `@${node.attrs.label}`
  },

  addNodeView() {
    return ({ node }) => {
      const dom = document.createElement('span')
      dom.className = 'mention'
      dom.dataset.mention = ''
      dom.dataset.memberId = node.attrs.id
      dom.dataset.testid = 'mention'
      dom.contentEditable = 'false'
      const stop = watchEffect(() => renderChip(dom, node.attrs.id, node.attrs.label))
      return { dom, destroy: stop }
    }
  },

  markdownTokenizer: {
    name: 'mention',
    level: 'inline',
    start: (src: string) => src.search(MENTION_ANYWHERE),
    tokenize(src: string) {
      const match = MENTION_AT_START.exec(src)
      if (!match) return undefined
      return { type: 'mention', raw: match[0], label: match[1], id: match[2] }
    },
  },

  parseMarkdown(token, helpers) {
    return helpers.createNode('mention', { id: token.id, label: token.label })
  },

  renderMarkdown(node: JSONContent) {
    return mentionMarkdown(String(node.attrs?.id ?? ''), String(node.attrs?.label ?? ''))
  },
})
