import { Node, mergeAttributes, type JSONContent } from '@tiptap/core'
import { watchEffect } from 'vue'
import { initials } from '@/lib/people'

/**
 * Mentions « @ » dans les commentaires.
 *
 * Une mention s'écrit dans le markdown `@[Nom](member:ID)` : le nom garde le texte lisible
 * depuis l'API, MCP ou un export, l'identifiant (fiche de membre, ou `owner` pour le
 * propriétaire) sert à prévenir la personne. À l'affichage, le nom et la photo viennent
 * des utilisateurs, pour suivre un changement de nom ; le nom écrit sert de repli.
 */
export type MentionCandidate = { id: string; name: string; picture?: string }

const MENTION_SOURCE = String.raw`@\[([^\]\n]*)\]\(member:([A-Za-z0-9_-]{1,128})\)`
const MENTION_AT_START = new RegExp(`^${MENTION_SOURCE}`)
const MENTION_ANYWHERE = new RegExp(MENTION_SOURCE)

/** Nom écrit dans le markdown : ni crochet ni saut de ligne, pour ne pas casser la syntaxe. */
const writtenName = (name: string) =>
  name
    .replace(/[[\]\n\r]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim() || 'membre'

/** Markdown d'une mention. */
export const mentionMarkdown = (id: string, name: string) => `@[${writtenName(name)}](member:${id})`

/** Identifiants mentionnés par un commentaire, une fois chacun, dans l'ordre d'apparition. */
export function commentMentions(markdown: string): string[] {
  const ids: string[] = []
  for (const match of markdown.matchAll(new RegExp(MENTION_SOURCE, 'g'))) {
    const id = match[2]!
    if (!ids.includes(id)) ids.push(id)
  }
  return ids
}

/**
 * Recherche en cours après un « @ » : le texte saisi depuis l'arobase jusqu'au curseur, ou
 * `null` hors mention. L'arobase doit ouvrir un mot (début de ligne ou après une espace),
 * pour ne pas réagir au milieu d'une adresse e-mail.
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

/** Membres proposés pour une recherche : un mot du nom commence par la saisie (sans accents). */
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
 * Source des noms et photos affichés dans les mentions (les utilisateurs). Lue dans
 * un effet réactif : une mention rendue avant le chargement des membres se met à jour.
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

/** Nœud « mention » de l'éditeur markdown : `@[Nom](member:ID)`, affiché avatar + nom. */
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
