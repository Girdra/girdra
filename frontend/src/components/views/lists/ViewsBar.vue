<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { Lock, Pin, Plus, Star } from '@lucide/vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import Input from '@/components/ui/Input.vue'
import { viewMenu } from '@/lib/viewMenu'
import { VIEW_ICONS, viewIconComponent } from '@/lib/viewIcons'
import type { ViewTab } from '@/lib/listViews'
import { cn } from '@/lib/utils'
import { dropIntent } from '@/lib/dropIntent'
import { finalIndex } from '@/lib/treeDrop'
import { useShareDialog } from '@/composables/useShareDialog'

/**
 * Barre de vues d'une liste : la vue active est très marquée, l'état de chaque vue (épinglée,
 * protégée, par défaut, modifiée) se lit sur son onglet, et son menu propose toutes ses actions.
 */
const props = defineProps<{
  tabs: ViewTab[]
  activeId: string
  busy?: boolean
  /** La vue active a des changements non enregistrés. */
  modified?: boolean
  /** Vues qui ont des changements non enregistrés, ouvertes ou non. */
  modifiedIds?: string[]
  /** Vues enregistrées automatiquement. */
  autosaveIds?: string[]
  /** Utilisateur non administrateur : consulte les vues partagées sans les gérer. */
  readonly?: boolean
}>()
const emit = defineEmits<{
  select: [id: string]
  add: []
  rename: [id: string, name: string]
  icon: [id: string, icon: string]
  'toggle-pin': [id: string]
  'toggle-default': [id: string]
  'toggle-protected': [id: string]
  duplicate: [id: string]
  'save-template': [id: string]
  /** `delta` : nombre de places parmi les vues du même groupe (négatif vers le début). */
  move: [id: string, delta: number]
  'move-to-start': [id: string]
  'copy-link': [id: string]
  remove: [id: string]
  autosave: [id: string, enabled: boolean]
}>()

const shareDialog = useShareDialog()
const activeTab = computed(() => props.tabs.find((tab) => tab.id === props.activeId))
const dialog = ref<{ kind: 'rename' | 'icon' | 'remove'; id: string } | null>(null)
const draftName = ref('')
const tabButtons = ref<Record<string, HTMLElement | null>>({})
const draggedTab = ref<string | null>(null)
const dialogTab = computed(() => props.tabs.find((tab) => tab.id === dialog.value?.id))
const persisted = computed(() => props.tabs.filter((tab) => !tab.builtin))

function neighbours(tab: ViewTab) {
  const group = persisted.value.filter((entry) => entry.pinned === tab.pinned)
  const index = group.findIndex((entry) => entry.id === tab.id)
  return { canLeft: index > 0, canRight: index >= 0 && index < group.length - 1 }
}
const entriesFor = (tab: ViewTab) =>
  viewMenu(tab, neighbours(tab), Boolean(props.autosaveIds?.includes(tab.id))).filter(
    (entry) => entry.id !== 'export' || tab.id === props.activeId,
  )
const isModified = (tab: ViewTab) =>
  Boolean(props.modifiedIds?.includes(tab.id) || (props.modified && props.activeId === tab.id))

function focusTab(id: string) {
  tabButtons.value[id]?.focus()
}

/**
 * Où tomberait l'onglet glissé sur `id` : avant ou après (moitié gauche / droite de l'onglet, comme
 * les moitiés haute / basse des lignes), ou en première position sur une vue intégrée. `null` quand
 * le dépôt est refusé ou ne change rien.
 */
function dropPlan(event: DragEvent, id: string) {
  const source = props.tabs.findIndex((tab) => tab.id === draggedTab.value)
  const target = props.tabs.findIndex((tab) => tab.id === id)
  const dragged = props.tabs[source]
  const destination = props.tabs[target]
  if (
    source < 0 ||
    target < 0 ||
    source === target ||
    !dragged ||
    !destination ||
    dragged.builtin ||
    (!destination.builtin && dragged.pinned !== destination.pinned)
  )
    return null
  if (destination.builtin) return { dragged, start: true as const }
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  // Sans mesure, l'onglet prend la place de celui qu'il vise.
  const position =
    rect.width <= 0
      ? source < target
        ? 'after'
        : 'before'
      : dropIntent(event.clientX - rect.left, rect.width, false) === 'before'
        ? 'before'
        : 'after'
  const final = finalIndex(source, target, position)
  return final === null ? null : { dragged, start: false as const, delta: final - source, position }
}
/** Trait de 2 px au bord de l'onglet visé : à gauche pour « avant », à droite pour « après ». */
const dropHint = ref<{ id: string; position: 'before' | 'after' | 'start' } | null>(null)
function overTab(event: DragEvent, id: string) {
  const plan = dropPlan(event, id)
  if (!plan) {
    dropHint.value = null
    return
  }
  event.preventDefault()
  const position = plan.start ? 'start' : plan.position
  if (dropHint.value?.id !== id || dropHint.value.position !== position)
    dropHint.value = { id, position }
}
function endTabDrag() {
  draggedTab.value = null
  dropHint.value = null
}
function dropTab(event: DragEvent, id: string) {
  const plan = dropPlan(event, id)
  endTabDrag()
  if (!plan) return
  if (plan.start) emit('move-to-start', plan.dragged.id)
  else emit('move', plan.dragged.id, plan.delta)
}

function onTabKeydown(event: KeyboardEvent, index: number) {
  const last = props.tabs.length - 1
  const target =
    event.key === 'ArrowRight'
      ? (index + 1) % props.tabs.length
      : event.key === 'ArrowLeft'
        ? (index - 1 + props.tabs.length) % props.tabs.length
        : event.key === 'Home'
          ? 0
          : event.key === 'End'
            ? last
            : -1
  if (target >= 0) {
    event.preventDefault()
    const tab = props.tabs[target]!
    emit('select', tab.id)
    void nextTick(() => focusTab(tab.id))
  }
}

function openDialog(kind: 'rename' | 'icon' | 'remove', tab: ViewTab) {
  draftName.value = tab.name
  dialog.value = { kind, id: tab.id }
}

/** Exécute le choix `id` du menu de la vue `tab`. */
function run(tab: ViewTab, id: string) {
  switch (id) {
    case 'rename':
    case 'icon':
    case 'remove':
      return openDialog(id, tab)
    case 'pin':
      return emit('toggle-pin', tab.id)
    case 'default':
      return emit('toggle-default', tab.id)
    case 'duplicate':
      return emit('duplicate', tab.id)
    case 'save-template':
      return emit('save-template', tab.id)
    case 'move-left':
      return emit('move', tab.id, -1)
    case 'move-right':
      return emit('move', tab.id, 1)
    case 'copy-link':
      return emit('copy-link', tab.id)
    case 'export':
      return emit('export')
    case 'share':
      return shareDialog.open({ level: 'view', id: tab.id, name: tab.name })
    case 'protect':
      return emit('toggle-protected', tab.id)
    case 'autosave':
      return emit('autosave', tab.id, !props.autosaveIds?.includes(tab.id))
  }
}

function submitRename() {
  if (dialog.value && draftName.value.trim())
    emit('rename', dialog.value.id, draftName.value.trim())
  dialog.value = null
}

function chooseIcon(icon: string) {
  if (dialog.value) emit('icon', dialog.value.id, icon)
  dialog.value = null
}

function confirmRemove() {
  if (dialog.value) emit('remove', dialog.value.id)
  dialog.value = null
}
</script>

<template>
  <div class="flex min-w-0 items-center gap-1">
    <div
      role="tablist"
      aria-label="Vues de la liste"
      class="flex min-w-0 flex-1 items-end gap-0.5 overflow-x-auto overflow-y-hidden"
    >
      <template v-for="(tab, index) in tabs" :key="tab.id">
        <component
          :is="tab.builtin || readonly ? 'div' : ItemContextMenu"
          v-bind="
            tab.builtin || readonly
              ? {}
              : { entries: entriesFor(tab), label: `Actions de la vue ${tab.name}` }
          "
          @select="(id: string) => run(tab, id)"
        >
          <div class="group relative flex shrink-0 items-center">
            <button
              :ref="(element) => (tabButtons[tab.id] = element as HTMLElement | null)"
              type="button"
              role="tab"
              :aria-selected="activeId === tab.id"
              :tabindex="activeId === tab.id ? 0 : -1"
              :class="
                cn(
                  'ds-body-sm relative inline-flex h-10 items-center gap-1.5 px-2 transition-colors focus-visible:shadow-focus focus-visible:outline-none after:absolute after:inset-x-1 after:-bottom-px after:h-0.5 after:rounded-full',
                  activeId === tab.id
                    ? 'font-medium text-foreground after:bg-foreground'
                    : 'text-fg-secondary after:bg-transparent hover:text-foreground',
                  draggedTab === tab.id && 'opacity-40',
                  dropHint?.id === tab.id &&
                    dropHint.position === 'before' &&
                    'shadow-[inset_2px_0_0_var(--color-border-brand)]',
                  dropHint?.id === tab.id &&
                    dropHint.position === 'after' &&
                    'shadow-[inset_-2px_0_0_var(--color-border-brand)]',
                  dropHint?.id === tab.id && dropHint.position === 'start' && 'bg-selected',
                )
              "
              @click="emit('select', tab.id)"
              @keydown="onTabKeydown($event, index)"
              :draggable="!tab.builtin && !busy && !readonly"
              @dragstart="draggedTab = tab.id"
              @dragend="endTabDrag"
              @dragover="overTab($event, tab.id)"
              @dragleave="dropHint?.id === tab.id && (dropHint = null)"
              @drop.prevent="dropTab($event, tab.id)"
            >
              <component
                :is="viewIconComponent(tab.kind, tab.icon)"
                class="size-4 shrink-0"
                aria-hidden="true"
              />
              <span class="max-w-40 truncate" :title="tab.name">{{ tab.name }}</span>
              <Pin
                v-if="tab.pinned && !tab.builtin"
                class="size-3 shrink-0 text-ic-secondary"
                aria-label="Vue épinglée"
              />
              <Lock v-if="tab.protected" class="size-3 shrink-0" aria-label="Vue protégée" />
              <Star
                v-if="tab.isDefault"
                class="size-3 shrink-0 text-fg-warning"
                aria-label="Vue par défaut"
              />
              <template v-if="isModified(tab)">
                <span aria-hidden="true" class="size-1.5 shrink-0 rounded-full bg-fg-warning" />
                <span class="sr-only">(modifiée)</span>
              </template>
            </button>
          </div>
        </component>
      </template>
    </div>
    <!-- Hors de la liste d'onglets (un onglet ne contient que son bouton) : actions de la vue active ; clic droit sur un onglet pour les autres. -->
    <ItemActionsMenu
      v-if="activeTab && !readonly"
      :label="`Actions de la vue ${activeTab.name}`"
      :entries="entriesFor(activeTab)"
      class="size-8 pointer-fine:opacity-100"
      @select="(id: string) => run(activeTab!, id)"
    />
    <Button
      v-if="!readonly"
      variant="ghost"
      size="sm"
      class="h-7 shrink-0 px-2 text-fg-secondary max-sm:min-h-11 max-sm:min-w-11 max-sm:px-0"
      :disabled="busy"
      @click="emit('add')"
    >
      <Plus class="size-4" aria-hidden="true" /><span class="max-sm:sr-only">Vue</span>
    </Button>
  </div>

  <Modal :open="dialog?.kind === 'rename'" title="Renommer la vue" @close="dialog = null">
    <form class="space-y-4" @submit.prevent="submitRename">
      <label class="grid gap-1 text-sm">
        Nom de la vue
        <Input v-model="draftName" required maxlength="80" />
      </label>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="dialog = null">Annuler</Button>
        <Button type="submit" :disabled="!draftName.trim()">Renommer</Button>
      </div>
    </form>
  </Modal>
  <Modal :open="dialog?.kind === 'icon'" title="Icône de la vue" @close="dialog = null">
    <div class="flex flex-wrap gap-2" role="group" aria-label="Icônes disponibles">
      <button
        v-for="icon in VIEW_ICONS"
        :key="icon.name"
        type="button"
        :aria-label="icon.label"
        :aria-pressed="dialogTab?.icon === icon.name"
        class="grid size-11 place-items-center rounded-lg border hover:bg-accent aria-pressed:border-primary aria-pressed:bg-accent"
        @click="chooseIcon(icon.name)"
      >
        <component :is="icon.component" class="size-5" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="rounded-lg border px-3 text-sm hover:bg-accent"
        @click="chooseIcon('')"
      >
        Icône du type
      </button>
    </div>
  </Modal>
  <Modal :open="dialog?.kind === 'remove'" title="Supprimer la vue" @close="dialog = null">
    <div class="space-y-4">
      <p class="text-sm">
        La vue « {{ dialogTab?.name }} » sera archivée. Les éléments de la liste ne sont pas
        modifiés.
      </p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="dialog = null">Annuler</Button>
        <Button variant="danger" @click="confirmRemove">Supprimer la vue</Button>
      </div>
    </div>
  </Modal>
</template>
