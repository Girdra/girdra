<script setup lang="ts">
import { computed } from 'vue'
import Kbd from '@/components/ds/Kbd.vue'
import Modal from '@/components/ui/Modal.vue'
import { SHORTCUTS, formatChord, type ShortcutGroup } from '@/lib/shortcuts'
import { t } from '@/i18n'

/**
 * `?` help: all the shortcuts of the registry, those of the list commands and the global setting.
 */
const props = defineProps<{
  open: boolean
  /** Shortcuts chosen by the member in the commands of their lists. */
  listCommands?: Array<{ label: string; shortcut: string }>
}>()
const enabled = defineModel<boolean>('enabled', { default: true })
const emit = defineEmits<{ close: [] }>()

const GROUPS: Array<{ id: ShortcutGroup; name: string }> = [
  { id: 'general', name: t('shortcuts.group.general') },
  { id: 'navigation', name: t('search.navigation') },
  { id: 'creation', name: t('shortcuts.group.creation') },
  { id: 'items', name: t('common.items') },
]
const groups = computed(() =>
  GROUPS.map(({ id: group, name }) => ({
    name,
    shortcuts: SHORTCUTS.filter((shortcut) => shortcut.group === group).map((shortcut) => ({
      id: shortcut.id,
      label: shortcut.label,
      keys: shortcut.chords.map((chord) => formatChord(chord)),
    })),
  })).filter((group) => group.shortcuts.length),
)
</script>

<template>
  <Modal
    :open="props.open"
    :title="t('nav.shortcuts')"
    :description="t('shortcuts.hint')"
    @close="emit('close')"
  >
    <div class="space-y-5">
      <section v-for="group in groups" :key="group.name" :aria-label="group.name">
        <h3 class="ds-overline mb-2 text-fg-tertiary">{{ group.name }}</h3>
        <dl class="grid gap-1.5">
          <div
            v-for="shortcut in group.shortcuts"
            :key="shortcut.id"
            class="flex items-center justify-between gap-3 text-sm"
          >
            <dt class="min-w-0 break-words">{{ shortcut.label }}</dt>
            <dd class="flex shrink-0 items-center gap-1">
              <template v-for="(keys, index) in shortcut.keys" :key="index">
                <span v-if="index" class="ds-caption text-fg-tertiary">{{
                  t('shortcuts.then')
                }}</span>
                <Kbd>{{ keys }}</Kbd>
              </template>
            </dd>
          </div>
        </dl>
      </section>
      <section v-if="listCommands?.length" :aria-label="t('shortcuts.listCommands')">
        <h3 class="ds-overline mb-2 text-fg-tertiary">{{ t('shortcuts.listCommands') }}</h3>
        <dl class="grid gap-1.5">
          <div
            v-for="command in listCommands"
            :key="command.label + command.shortcut"
            class="flex items-center justify-between gap-3 text-sm"
          >
            <dt class="min-w-0 break-words">{{ command.label }}</dt>
            <dd class="shrink-0">
              <Kbd>{{ command.shortcut }}</Kbd>
            </dd>
          </div>
        </dl>
      </section>
      <p class="ds-caption text-fg-tertiary">
        {{ t('shortcuts.ignored') }}
      </p>
      <label class="flex items-center gap-2 border-t pt-4 text-sm">
        <input v-model="enabled" type="checkbox" />
        {{ t('shortcuts.enable') }}
      </label>
    </div>
  </Modal>
</template>
