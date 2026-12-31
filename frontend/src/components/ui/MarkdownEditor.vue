<script setup lang="ts">
import { EditorContent, useEditor } from '@tiptap/vue-3'
import type { Editor } from '@tiptap/core'
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { editorMarkdown, markdownExtensions } from '@/lib/markdownEditor'
import { filterMentionCandidates, mentionQuery, type MentionCandidate } from '@/lib/mentions'
import { initials } from '@/lib/people'

/**
 * Zone de texte markdown rendue en direct (titres, gras, italique, listes, cases à
 * cocher, code, citations, liens). `v-model` reçoit et renvoie du markdown.
 * En lecture seule, le même composant sert d'affichage : les liens s'ouvrent dans un
 * nouvel onglet et les cases ne sont pas modifiables.
 *
 * Avec `mentions`, un « @ » en début de mot propose ces personnes (flèches, Entrée ou
 * Tab pour choisir, Échap pour fermer) et insère une mention `@[Nom](member:ID)`.
 */
const props = withDefaults(
  defineProps<{
    modelValue: string
    label: string
    id?: string
    readonly?: boolean
    placeholder?: string
    mentions?: readonly MentionCandidate[]
  }>(),
  { id: undefined, readonly: false, placeholder: '', mentions: undefined },
)
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

// Dernier markdown émis : évite de réécrire le document (et de perdre le curseur)
// quand le parent renvoie la valeur qu'on vient de lui donner.
let emitted = props.modelValue

const listboxId = `mentions-${useId()}`
const query = ref<string | null>(null)
const range = ref({ from: 0, to: 0 })
const active = ref(0)
const suggestions = computed(() =>
  query.value === null || !props.mentions || props.readonly
    ? []
    : filterMentionCandidates(props.mentions, query.value),
)
const optionId = (index: number) => `${listboxId}-${index}`
const wrapper = ref<HTMLElement | null>(null)
const anchor = ref({ top: 0, left: 0 })

/** Place la liste sous l'arobase, sans dépasser la largeur de l'éditeur. */
function placeList(current: Editor) {
  const box = wrapper.value?.getBoundingClientRect()
  if (!box) return
  const caret = current.view.coordsAtPos(range.value.from)
  anchor.value = {
    top: caret.bottom - box.top + 4,
    left: Math.max(0, Math.min(caret.left - box.left, box.width - 256)),
  }
}

/** Repère un « @… » juste avant le curseur, dans le paragraphe courant. */
function trackMention(current: Editor) {
  const { empty, from, $from } = current.state.selection
  if (!props.mentions || !empty) {
    query.value = null
    return
  }
  const start = Math.max(0, $from.parentOffset - 48)
  const before = $from.parent.textBetween(start, $from.parentOffset, undefined, '\ufffc')
  const found = mentionQuery(before)
  if (found !== query.value) active.value = 0
  query.value = found
  if (found === null) return
  range.value = { from: from - found.length - 1, to: from }
  placeList(current)
}

function choose(candidate: MentionCandidate) {
  editor.value
    ?.chain()
    .focus()
    .insertContentAt(range.value, [
      { type: 'mention', attrs: { id: candidate.id, label: candidate.name } },
      { type: 'text', text: ' ' },
    ])
    .run()
  query.value = null
}

function handleKeyDown(_view: unknown, event: KeyboardEvent): boolean {
  const count = suggestions.value.length
  if (!count) return false
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    const step = event.key === 'ArrowDown' ? 1 : -1
    active.value = (active.value + step + count) % count
    return true
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    choose(suggestions.value[Math.min(active.value, count - 1)]!)
    return true
  }
  if (event.key === 'Escape') {
    query.value = null
    return true
  }
  return false
}

function attributes(readonly: boolean): Record<string, string> {
  return {
    ...(props.id ? { id: props.id } : {}),
    role: 'textbox',
    'aria-multiline': 'true',
    'aria-label': props.label,
    'aria-readonly': String(readonly),
    class: 'markdown-body',
  }
}

const editorProps = (readonly: boolean) => ({ attributes: attributes(readonly), handleKeyDown })

const editor = useEditor({
  extensions: markdownExtensions(props.placeholder),
  content: props.modelValue,
  contentType: 'markdown',
  editable: !props.readonly,
  editorProps: editorProps(props.readonly),
  onUpdate: ({ editor: current }) => {
    emitted = editorMarkdown(current)
    emit('update:modelValue', emitted)
    trackMention(current)
  },
  onSelectionUpdate: ({ editor: current }) => trackMention(current),
  onBlur: () => {
    query.value = null
  },
})

watch(
  () => props.modelValue,
  (value) => {
    if (!editor.value || value === emitted) return
    emitted = value
    editor.value.commands.setContent(value, { contentType: 'markdown', emitUpdate: false })
  },
)

watch(
  () => props.readonly,
  (readonly) => {
    if (!editor.value) return
    editor.value.setEditable(!readonly, false)
    editor.value.setOptions({ editorProps: editorProps(readonly) })
  },
)

// La liste se pilote au clavier depuis l'éditeur, qui garde le focus : la zone de texte
// annonce l'option active (aria-activedescendant).
watch([suggestions, active, editor], () => {
  const dom = editor.value?.view.dom
  if (!dom || !props.mentions) return
  const open = suggestions.value.length > 0
  dom.setAttribute('aria-autocomplete', 'list')
  if (open) {
    dom.setAttribute('aria-controls', listboxId)
    dom.setAttribute('aria-activedescendant', optionId(active.value))
  } else {
    dom.removeAttribute('aria-controls')
    dom.removeAttribute('aria-activedescendant')
  }
})

onBeforeUnmount(() => editor.value?.destroy())
</script>

<template>
  <div ref="wrapper" class="relative">
    <EditorContent
      :editor="editor"
      class="markdown-editor"
      :class="readonly ? 'is-readonly' : 'is-editable'"
    />
    <ul
      v-if="suggestions.length"
      :id="listboxId"
      role="listbox"
      aria-label="Mentionner un membre"
      data-testid="mention-suggestions"
      :style="{ top: `${anchor.top}px`, left: `${anchor.left}px` }"
      class="absolute z-20 grid w-64 gap-0.5 rounded-lg border border-line-subtle bg-background p-1 shadow-lg"
    >
      <li
        v-for="(candidate, index) in suggestions"
        :id="optionId(index)"
        :key="candidate.id"
        role="option"
        :aria-selected="index === active"
        class="ds-body-sm flex cursor-pointer items-center gap-2 rounded-md px-1.5 py-1"
        :class="index === active ? 'bg-hover' : ''"
        @mousedown.prevent="choose(candidate)"
        @mouseenter="active = index"
      >
        <Avatar aria-hidden="true" class="size-6">
          <AvatarImage v-if="candidate.picture" :src="candidate.picture" alt="" />
          <AvatarFallback class="ds-caption bg-tag-brand text-tag-brand-fg">{{
            initials(candidate.name)
          }}</AvatarFallback>
        </Avatar>
        <span class="min-w-0 flex-1 truncate">{{ candidate.name }}</span>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.markdown-editor :deep(.markdown-body) {
  outline: none;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
}
.markdown-editor.is-editable :deep(.markdown-body) {
  min-height: 7.5rem;
}
.markdown-editor :deep(.markdown-body > * + *) {
  margin-top: 0.5rem;
}
.markdown-editor :deep(h1) {
  font-size: 1.375rem;
  line-height: 1.3;
  font-weight: 700;
  margin-top: 1rem;
}
.markdown-editor :deep(h2) {
  font-size: 1.125rem;
  line-height: 1.35;
  font-weight: 700;
  margin-top: 0.875rem;
}
.markdown-editor :deep(h3) {
  font-size: 1rem;
  line-height: 1.4;
  font-weight: 600;
  margin-top: 0.75rem;
}
.markdown-editor :deep(.markdown-body > :first-child) {
  margin-top: 0;
}
.markdown-editor :deep(ul:not([data-type='taskList'])) {
  list-style: disc;
  padding-left: 1.5rem;
}
.markdown-editor :deep(ol) {
  list-style: decimal;
  padding-left: 1.5rem;
}
.markdown-editor :deep(li > p) {
  margin: 0;
}
.markdown-editor :deep(li + li) {
  margin-top: 0.125rem;
}
.markdown-editor :deep(ul[data-type='taskList']) {
  list-style: none;
  padding-left: 0.125rem;
}
.markdown-editor :deep(ul[data-type='taskList'] li) {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
}
.markdown-editor :deep(ul[data-type='taskList'] li > label) {
  flex: none;
  margin-top: 0.2rem;
  user-select: none;
}
.markdown-editor :deep(ul[data-type='taskList'] li > label input) {
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-bg-brand);
  cursor: pointer;
}
.markdown-editor.is-readonly :deep(ul[data-type='taskList'] li > label input) {
  cursor: default;
}
.markdown-editor :deep(ul[data-type='taskList'] li > div) {
  flex: 1 1 auto;
  min-width: 0;
}
.markdown-editor :deep(ul[data-type='taskList'] li[data-checked='true'] > div) {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}
.markdown-editor :deep(blockquote) {
  border-left: 3px solid var(--color-line-subtle, currentColor);
  padding-left: 0.75rem;
  color: var(--color-text-secondary);
}
.markdown-editor :deep(code) {
  font-family: var(--font-mono);
  font-size: 0.875em;
  background: var(--color-bg-subtle);
  border-radius: 0.25rem;
  padding: 0.1rem 0.3rem;
}
.markdown-editor :deep(pre) {
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  background: var(--color-bg-subtle);
  border-radius: 0.375rem;
  padding: 0.625rem 0.75rem;
  overflow-x: auto;
}
.markdown-editor :deep(pre code) {
  background: none;
  padding: 0;
  font-size: inherit;
}
.markdown-editor :deep(a) {
  color: var(--color-text-brand);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.markdown-editor :deep(.mention) {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  vertical-align: bottom;
  border-radius: 9999px;
  padding: 0 0.375rem 0 0.125rem;
  background: var(--color-bg-subtle);
  color: var(--color-text-brand);
  font-weight: 500;
}
.markdown-editor :deep(.mention-avatar) {
  display: inline-flex;
  width: 1rem;
  height: 1rem;
  flex: none;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 9999px;
  background: var(--color-tag-brand, var(--color-bg-subtle));
  color: var(--color-tag-brand-fg, currentColor);
  font-size: 0.5625rem;
  font-weight: 600;
}
.markdown-editor :deep(.mention-avatar img) {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.markdown-editor :deep(hr) {
  border: none;
  border-top: 1px solid var(--color-line-subtle, currentColor);
  margin: 0.75rem 0;
}
.markdown-editor :deep(p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  float: left;
  height: 0;
  pointer-events: none;
  color: var(--color-text-tertiary);
}
</style>
