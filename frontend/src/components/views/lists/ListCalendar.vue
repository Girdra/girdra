<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronLeft, ChevronRight } from '@/components/icons'
import CalendarEntry from '@/components/views/lists/CalendarEntry.vue'
import ItemPullRequestBadges from '@/components/views/lists/ItemPullRequestBadges.vue'
import Button from '@/components/ui/Button.vue'
import { useListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import { dayLabel, itemsByDay, monthGrid, monthLabel, todayKey } from '@/lib/calendar'
import { itemTitle } from '@/lib/listViews'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'
import { weekdayNames } from '@/i18n/format'

/**
 * Calendar view: month grid on a wide screen, agenda by day on a phone. A click on an item opens
 * it; items without a due date stay listed separately.
 */
const props = defineProps<{ items: OrganizationItem[] }>()
const { statuses, fields, open, selectedItemId } = useListContext()
const tagFieldId = computed(() => fields.value.find((field) => field.type === 'tags')?.id)

const MAX_PER_DAY = 3
const today = todayKey()
/** Current month; if it has no due date, the closest month that has one. */
function initialMonth() {
  const current = { year: Number(today.slice(0, 4)), month: Number(today.slice(5, 7)) - 1 }
  const days = [...itemsByDay(props.items).byDay.keys()]
  const key = (year: number, month: number) => `${year}-${String(month + 1).padStart(2, '0')}`
  if (!days.length || days.some((day) => day.startsWith(key(current.year, current.month))))
    return current
  const distance = (day: string) =>
    Math.abs(Date.parse(`${day}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`))
  const nearest = days.reduce((best, day) => (distance(day) < distance(best) ? day : best))
  return { year: Number(nearest.slice(0, 4)), month: Number(nearest.slice(5, 7)) - 1 }
}
const cursor = ref(initialMonth())
const expandedDay = ref('')
const weeks = computed(() => monthGrid(cursor.value.year, cursor.value.month, today))
const grouped = computed(() => itemsByDay(props.items))
const monthPrefix = computed(
  () => `${cursor.value.year}-${String(cursor.value.month + 1).padStart(2, '0')}`,
)
/** Days of this month that have items, for the agenda. */
const agenda = computed(() =>
  [...grouped.value.byDay.entries()]
    .filter(([day]) => day.startsWith(monthPrefix.value))
    .sort(([a], [b]) => a.localeCompare(b)),
)
const elsewhere = computed(
  () => [...grouped.value.byDay.keys()].filter((day) => !day.startsWith(monthPrefix.value)).length,
)

function shift(delta: number) {
  const date = new Date(Date.UTC(cursor.value.year, cursor.value.month + delta, 1))
  cursor.value = { year: date.getUTCFullYear(), month: date.getUTCMonth() }
  expandedDay.value = ''
}
function goToday() {
  cursor.value = { year: Number(today.slice(0, 4)), month: Number(today.slice(5, 7)) - 1 }
}
const tone = (item: OrganizationItem) =>
  toneOf(statuses.value.find((status) => status.name === item.status)?.color)
const kind = (item: OrganizationItem) => statusKind(statuses.value, item.status)
const shown = (day: string) => {
  const entries = grouped.value.byDay.get(day) ?? []
  return expandedDay.value === day ? entries : entries.slice(0, MAX_PER_DAY)
}
const hidden = (day: string) =>
  expandedDay.value === day
    ? 0
    : Math.max(0, (grouped.value.byDay.get(day)?.length ?? 0) - MAX_PER_DAY)
const [SUNDAY, ...OTHER_DAYS] = weekdayNames('short')
const WEEKDAYS = [...OTHER_DAYS, SUNDAY!]
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="ds-heading min-w-0 flex-1 capitalize" aria-live="polite">
        {{ monthLabel(cursor.year, cursor.month) }}
      </h3>
      <Button variant="outline" size="sm" @click="goToday">{{ t('date.today') }}</Button>
      <Button
        variant="outline"
        size="icon"
        class="size-8"
        :aria-label="t('date.previousMonth')"
        @click="shift(-1)"
      >
        <ChevronLeft class="size-4" aria-hidden="true" />
      </Button>
      <Button
        variant="outline"
        size="icon"
        class="size-8"
        :aria-label="t('date.nextMonth')"
        @click="shift(1)"
      >
        <ChevronRight class="size-4" aria-hidden="true" />
      </Button>
    </div>

    <div
      class="hidden overflow-hidden rounded-xl border border-line-subtle sm:block"
      role="grid"
      :aria-label="t('calendarView.title', { month: monthLabel(cursor.year, cursor.month) })"
    >
      <div role="row" class="grid grid-cols-7 bg-subtle">
        <div
          v-for="name in WEEKDAYS"
          :key="name"
          role="columnheader"
          class="ds-caption px-2 py-1.5 font-medium text-fg-secondary"
        >
          {{ name }}
        </div>
      </div>
      <div v-for="(week, index) in weeks" :key="index" role="row" class="grid grid-cols-7">
        <div
          v-for="cell in week"
          :key="cell.day"
          role="gridcell"
          :data-today="cell.today ? 'true' : undefined"
          :class="
            cn(
              'min-h-24 min-w-0 border-t border-l border-line-subtle p-1 first:border-l-0',
              !cell.inMonth && 'bg-subtle/60',
            )
          "
        >
          <span
            :class="
              cn(
                'ds-caption mb-1 grid size-6 place-items-center rounded-full',
                cell.today
                  ? 'bg-brand text-fg-on-brand'
                  : cell.inMonth
                    ? 'text-foreground'
                    : 'text-fg-tertiary',
              )
            "
            ><span class="sr-only">{{ dayLabel(cell.day, today) }}, </span
            ><span aria-hidden="true">{{ cell.date }}</span></span
          >
          <ul class="grid gap-0.5">
            <li v-for="item in shown(cell.day)" :key="item.id">
              <div
                :class="
                  cn(
                    'ds-caption rounded-md px-1.5 py-0.5 hover:bg-hover',
                    selectedItemId === item.id ? 'bg-selected' : 'bg-tag-slate',
                  )
                "
              >
                <CalendarEntry
                  :item="item"
                  :kind="kind(item)"
                  :tone="tone(item)"
                  :tag-field-id="tagFieldId"
                  @open="open(item)"
                />
                <ItemPullRequestBadges :item="item" compact />
              </div>
            </li>
            <li v-if="hidden(cell.day)">
              <button
                type="button"
                class="ds-caption w-full rounded-md px-1.5 py-0.5 text-left text-fg-secondary hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
                @click="expandedDay = cell.day"
              >
                {{ t('calendarView.more', { number: hidden(cell.day) }) }}
              </button>
            </li>
          </ul>
        </div>
      </div>
    </div>

    <div class="space-y-3 sm:hidden">
      <p v-if="!agenda.length" class="ds-body-sm text-fg-tertiary" role="status">
        {{ t('calendarView.noneIn', { month: monthLabel(cursor.year, cursor.month) }) }}
      </p>
      <section v-for="[day, entries] in agenda" :key="day">
        <h4 class="ds-overline mb-1 text-fg-tertiary">{{ dayLabel(day, today) }}</h4>
        <ul class="grid gap-1">
          <li v-for="item in entries" :key="item.id">
            <div
              class="ds-body-sm flex min-h-11 items-center rounded-lg border border-line-subtle bg-surface px-3 hover:bg-hover"
            >
              <CalendarEntry
                :item="item"
                :kind="kind(item)"
                :tone="tone(item)"
                :tag-field-id="tagFieldId"
                @open="open(item)"
              />
              <ItemPullRequestBadges :item="item" compact />
            </div>
          </li>
        </ul>
      </section>
    </div>

    <p v-if="elsewhere" class="ds-caption text-fg-tertiary">
      {{ t('calendarView.elsewhere', { count: elsewhere }) }}
    </p>

    <section v-if="grouped.undated.length" :aria-label="t('calendarView.undatedItems')">
      <h4 class="ds-overline mb-1 text-fg-tertiary">{{ t('calendarView.undated') }}</h4>
      <ul class="grid gap-1">
        <li v-for="item in grouped.undated" :key="item.id">
          <div class="ds-body-sm flex min-h-9 items-center rounded-lg px-2 hover:bg-hover">
            <CalendarEntry
              :item="item"
              :kind="kind(item)"
              :tone="tone(item)"
              :tag-field-id="tagFieldId"
              @open="open(item)"
            />
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>
