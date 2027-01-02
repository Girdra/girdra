<script setup lang="ts">
import { computed, inject } from 'vue'
import { CalendarClock } from '@/components/icons'
import TagChips from '@/components/ds/TagChips.vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import ItemPullRequestBadges from '@/components/views/lists/ItemPullRequestBadges.vue'
import ChecklistProgressBadge from '@/components/views/lists/ChecklistProgressBadge.vue'
import ItemAssignees from '@/components/views/lists/ItemAssignees.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import ShowMoreRows from '@/components/views/lists/ShowMoreRows.vue'
import { renderWindow, useRenderLimits } from '@/lib/renderWindow'
import { reportRendered } from '@/composables/useRenderedItems'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { CustomValue, OrganizationField, OrganizationItem } from '@/lib/api'
import { fieldIdOf, isFieldColumn } from '@/lib/customFields'
import { itemDueAt, itemTitle, itemType } from '@/lib/listViews'
import { sourcePath, sourceUnavailableLabel } from '@/lib/sourceLinks'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'
import { formatDate } from '@/i18n/format'

/** Cards view: title, properties and selected fields; a card opens with a click. */
const props = defineProps<{
  items: OrganizationItem[]
  columnIds: string[]
  fieldById?: Map<string, OrganizationField>
}>()
const context = inject<ListContext>(LIST_CONTEXT_KEY)
const selectedItemId = computed(() => context?.selectedItemId.value ?? '')
const open = context?.open ?? (() => undefined)
const menuFor = context?.menuFor ?? (() => [])
const runMenu = context?.runMenu ?? (() => undefined)
const editable = context?.editable ?? ((item: OrganizationItem) => !item.sourceRef)
const changeField =
  context?.changeField ??
  ((_item: OrganizationItem, _field: OrganizationField, _value: CustomValue | null) => undefined)
const invalidField = context?.invalidField ?? ((_message: string) => undefined)
const { limitOf, showMore } = useRenderLimits()
/** Mounted cards: a window, plus the open card. */
const shownItems = computed(() =>
  renderWindow(props.items, limitOf('cards'), (item) => item.id === selectedItemId.value).map(
    (entry) => entry.row,
  ),
)
reportRendered(context?.reportRendered, 'cards', () => shownItems.value.map((item) => item.id))
const customColumns = () =>
  props.columnIds
    .filter(isFieldColumn)
    .map((column) => props.fieldById?.get(fieldIdOf(column)))
    .filter((field): field is OrganizationField => Boolean(field) && field.type !== 'tags')
const tagsField = computed(() =>
  [...(props.fieldById?.values() ?? [])].find((field) => field.type === 'tags'),
)

const dueLabel = (item: OrganizationItem) => formatDate(itemDueAt(item), { timeZone: 'UTC' })
</script>

<template>
  <ul class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
    <li v-for="item in shownItems" :key="item.id" class="min-w-0">
      <ItemContextMenu
        :entries="menuFor(item)"
        :label="t('item.actionsOf', { title: itemTitle(item) })"
        @select="(id) => runMenu(item, id)"
      >
        <article
          :class="
            cn(
              'group flex h-full min-w-0 cursor-pointer flex-col gap-2 rounded-xl border border-line-subtle bg-surface p-4 shadow-xs transition-shadow hover:border-line-strong hover:shadow-sm',
              selectedItemId === item.id && 'border-line-brand bg-selected',
            )
          "
          @click="open(item)"
        >
          <div class="flex items-start gap-2">
            <h4 class="min-w-0 flex-1 font-medium break-words">
              <PublicIdCopy v-if="item.publicId" :public-id="item.publicId" />
              <RouterLink
                v-if="sourcePath(item)"
                :to="sourcePath(item)!"
                class="text-fg-brand hover:underline"
                @click.stop
              >
                {{ itemTitle(item) }}
              </RouterLink>
              <span v-else>{{ itemTitle(item) }}</span>
              <span
                v-if="item.sourceRef && !sourcePath(item)"
                class="ds-caption ml-2 text-fg-tertiary"
                role="status"
              >
                {{ sourceUnavailableLabel(item) }}
              </span>
            </h4>
            <ItemActionsMenu
              :label="t('item.actionsOf', { title: itemTitle(item) })"
              :entries="menuFor(item)"
              class="-mt-1 -mr-2"
              @select="(id) => runMenu(item, id)"
            />
          </div>
          <ItemPullRequestBadges :item="item" />
          <ChecklistProgressBadge :item="item" />
          <ItemAssignees :assignees="item.assignees" />
          <TagChips
            v-if="tagsField"
            :tags="
              item.fields?.[tagsField.id]?.type === 'tags' ? item.fields[tagsField.id]?.options : []
            "
            :label="t('item.tagsOf', { title: itemTitle(item) })"
          />
          <dl v-if="customColumns().length" class="grid min-w-0 gap-1.5">
            <div
              v-for="field in customColumns()"
              :key="field.id"
              class="flex min-w-0 items-center justify-between gap-2 text-xs"
            >
              <dt class="min-w-0 truncate text-fg-tertiary" :title="field.name">
                {{ field.name }}
              </dt>
              <dd class="min-w-0 max-w-[65%] text-right">
                <FieldCell
                  :field="field"
                  :value="item.fields?.[field.id]"
                  :item-label="itemTitle(item)"
                  :readonly="!editable(item)"
                  @change="changeField(item, field, $event)"
                  @invalid="invalidField($event)"
                />
              </dd>
            </div>
          </dl>
          <div class="mt-auto flex min-w-0 flex-wrap items-center gap-2">
            <ItemTypeChip
              v-if="columnIds.includes('type') && itemType(item)"
              :name="itemType(item)"
            />
            <span
              v-if="columnIds.includes('dueAt') && itemDueAt(item)"
              class="ds-caption inline-flex items-center gap-1 text-fg-secondary"
            >
              <CalendarClock class="size-3.5" aria-hidden="true" />{{ dueLabel(item) }}
            </span>
          </div>
        </article>
      </ItemContextMenu>
    </li>
    <li v-if="shownItems.length < items.length" class="col-span-full">
      <ShowMoreRows :shown="shownItems.length" :total="items.length" @more="showMore('cards')" />
    </li>
  </ul>
</template>
