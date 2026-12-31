import { Editor, type AnyExtension } from '@tiptap/core'
import { TaskItem, TaskList } from '@tiptap/extension-list'
import { Placeholder } from '@tiptap/extensions'
import { Markdown } from '@tiptap/markdown'
import StarterKit from '@tiptap/starter-kit'
import { Mention } from '@/lib/mentions'

/**
 * “Live” markdown editor for descriptions: the text is rendered while typing (markdown shortcuts:
 * `# `, `- `, `1. `, `[ ] `, `> `, ``` ``` ```, `**bold**`, `*italic*`, `` `code` ``,
 * `[text](url)`), but markdown is what gets stored. Only the elements that markdown can write are
 * enabled: no underline, color or free HTML, so that a description read through the API, MCP or an
 * export stays readable as it is.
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

/** Markdown produced by the editor, without extra spaces at the end of the text. */
export function editorMarkdown(editor: Editor): string {
  return editor.isEmpty ? '' : editor.getMarkdown().trimEnd()
}

/** Editor without an interface, used by the tests and to normalize markdown. */
export function createMarkdownEditor(markdown: string, editable = true): Editor {
  return new Editor({
    extensions: markdownExtensions(),
    content: markdown,
    contentType: 'markdown',
    editable,
  })
}
