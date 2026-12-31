import { Editor, type AnyExtension } from '@tiptap/core'
import { TaskItem, TaskList } from '@tiptap/extension-list'
import { Placeholder } from '@tiptap/extensions'
import { Markdown } from '@tiptap/markdown'
import StarterKit from '@tiptap/starter-kit'
import { Mention } from '@/lib/mentions'

/**
 * Éditeur de description en markdown « en direct » : la saisie est rendue au fil de
 * l'eau (raccourcis markdown : `# `, `- `, `1. `, `[ ] `, `> `, ``` ``` ```, `**gras**`,
 * `*italique*`, `` `code` ``, `[texte](url)`), mais le stockage reste du markdown.
 *
 * Seuls les éléments que le markdown sait écrire sont activés : pas de souligné, de
 * couleur ni d'HTML libre, pour que la description relue par l'API, MCP ou un export
 * reste lisible telle quelle.
 */
export function markdownExtensions(placeholder = ''): AnyExtension[] {
  return [
    StarterKit.configure({
      heading: { levels: [1, 2, 3] },
      underline: false,
      link: {
        openOnClick: false,
        autolink: true,
        defaultProtocol: 'https',
        HTMLAttributes: { rel: 'noopener noreferrer nofollow', target: '_blank' },
      },
    }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Placeholder.configure({ placeholder }),
    Mention,
    Markdown.configure({ indentation: { style: 'space', size: 2 } }),
  ]
}

/** Markdown produit par l'éditeur, sans espace superflu en fin de texte. */
export function editorMarkdown(editor: Editor): string {
  return editor.isEmpty ? '' : editor.getMarkdown().trimEnd()
}

/** Éditeur sans interface, utilisé par les tests et pour normaliser un markdown. */
export function createMarkdownEditor(markdown: string, editable = true): Editor {
  return new Editor({
    extensions: markdownExtensions(),
    content: markdown,
    contentType: 'markdown',
    editable,
  })
}
