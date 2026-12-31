<script setup lang="ts">
import { computed } from 'vue'
import Kbd from '@/components/ds/Kbd.vue'
import Modal from '@/components/ui/Modal.vue'
import { SHORTCUTS, formatChord, type ShortcutGroup } from '@/lib/shortcuts'

/** Aide `?` : tous les raccourcis du registre, ceux des commandes de liste et le réglage global. */
const props = defineProps<{
  open: boolean
  /** Raccourcis choisis par l'utilisateur dans les commandes de ses listes. */
  listCommands?: Array<{ label: string; shortcut: string }>
}>()
const enabled = defineModel<boolean>('enabled', { default: true })
const emit = defineEmits<{ close: [] }>()

const ORDER: ShortcutGroup[] = ['Général', 'Navigation', 'Création', 'Éléments']
const groups = computed(() =>
  ORDER.map((name) => ({
    name,
    shortcuts: SHORTCUTS.filter((shortcut) => shortcut.group === name).map((shortcut) => ({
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
    title="Raccourcis clavier"
    description="Chaque raccourci double une commande accessible à la souris."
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
                <span v-if="index" class="ds-caption text-fg-tertiary">puis</span>
                <Kbd>{{ keys }}</Kbd>
              </template>
            </dd>
          </div>
        </dl>
      </section>
      <section v-if="listCommands?.length" aria-label="Commandes de liste">
        <h3 class="ds-overline mb-2 text-fg-tertiary">Commandes de liste</h3>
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
        Les touches simples sont ignorées pendant une saisie ou quand une fenêtre est ouverte.
      </p>
      <label class="flex items-center gap-2 border-t pt-4 text-sm">
        <input v-model="enabled" type="checkbox" />
        Activer les raccourcis clavier
      </label>
    </div>
  </Modal>
</template>
