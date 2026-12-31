<script setup lang="ts">
import { ref } from 'vue'
import { Bug, ListTodo, Rocket } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import EmptyState from '@/components/ui/EmptyState.vue'
import AvatarStack from '@/components/ds/AvatarStack.vue'
import CountBadge from '@/components/ds/CountBadge.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Kbd from '@/components/ds/Kbd.vue'
import PriorityFlag from '@/components/ds/PriorityFlag.vue'
import PropertyRow from '@/components/ds/PropertyRow.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import TypeChip from '@/components/ds/TypeChip.vue'
import { useToast } from '@/composables/useToast'
import { STATUS_KIND_LABEL, type StatusKind } from '@/lib/statusKind'
import { TONES } from '@/lib/tones'
import { t } from '@/i18n'

/** Showcase of the design system components, only available in development. */
const kinds = Object.keys(STATUS_KIND_LABEL) as StatusKind[]
const LONG = 'Prepare the grant application for the energy renovation of the roof'
const people = ['Ada Lovelace', 'Alan Turing', 'Grace Hopper', 'Linus Torvalds'].map((name) => ({
  name,
}))
const toast = useToast()
const editing = ref(false)
const title = ref('Attic insulation')
</script>

<template>
  <div class="mx-auto grid max-w-4xl gap-8 p-6">
    <header>
      <h2 class="ds-title-lg">Design system</h2>
      <p class="ds-body text-fg-secondary">
        Business components — light and dark through the theme.
      </p>
    </header>

    <section class="grid gap-3" aria-labelledby="ds-types">
      <h2 id="ds-types" class="ds-heading">Types and statuses</h2>
      <div class="flex flex-wrap gap-2">
        <TypeChip name="Task" :icon="ListTodo" tone="blue" />
        <TypeChip name="Bug" :icon="Bug" tone="red" />
        <TypeChip name="Milestone" :icon="Rocket" tone="brand" />
        <TypeChip :name="LONG" :icon="ListTodo" tone="green" />
        <TypeChip name="Task" :icon="ListTodo" tone="blue" compact />
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <span v-for="kind in kinds" :key="kind" class="flex items-center gap-1.5">
          <StatusIcon :kind="kind" /> <span class="ds-caption">{{ STATUS_KIND_LABEL[kind] }}</span>
        </span>
      </div>
      <div class="flex flex-wrap gap-2">
        <StatusPill v-for="tone in TONES" :key="tone" :label="tone" kind="doing" :tone="tone" />
      </div>
      <div class="flex flex-wrap gap-2">
        <StatusPill :label="LONG" kind="review" tone="amber" />
        <StatusPill :label="t('common.done')" kind="done" tone="green" variant="dot" />
        <StatusPill :label="t('status.kind.blocked')" kind="blocked" tone="red" variant="dot" />
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-small">
      <h2 id="ds-small" class="ds-heading">Priority, people, counters, keys</h2>
      <div class="flex flex-wrap items-center gap-4">
        <PriorityFlag label="Urgent" level="urgent" />
        <PriorityFlag label="High" level="high" />
        <PriorityFlag label="Normal" level="normal" />
        <PriorityFlag label="Low" level="low" />
        <PriorityFlag label="High" level="high" compact />
        <AvatarStack :people="people" />
        <CountBadge :count="4" tone="brand" />
        <CountBadge :count="240" />
        <span class="flex items-center gap-1"><Kbd>⌘</Kbd><Kbd>K</Kbd></span>
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-props">
      <h2 id="ds-props" class="ds-heading">{{ t('panel.properties') }}</h2>
      <div class="grid max-w-md gap-1 rounded-lg border p-3">
        <PropertyRow v-model:editing="editing" :label="t('common.title')">
          {{ title }}
          <template #editor="{ cancel }">
            <input
              v-model="title"
              :aria-label="t('common.title')"
              class="h-8 w-full rounded-md border border-line-input bg-surface px-2"
              @keydown.enter="editing = false"
              @keydown.esc="cancel"
            />
          </template>
        </PropertyRow>
        <PropertyRow :label="t('item.dueDate')" empty placeholder="No due date" />
        <PropertyRow :label="t('fieldType.amount')" error="Invalid amount">abc</PropertyRow>
        <PropertyRow :label="LONG" readonly>{{ LONG }}</PropertyRow>
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-alerts">
      <h2 id="ds-alerts" class="ds-heading">Messages and notifications</h2>
      <InlineAlert variant="info" title="Information">Templates are shared.</InlineAlert>
      <InlineAlert variant="success" :title="t('common.saved')"
        >Your changes are up to date.</InlineAlert
      >
      <InlineAlert variant="warning" title="Warning">This list has no statuses.</InlineAlert>
      <InlineAlert variant="error" :title="t('common.error')">Could not save.</InlineAlert>
      <InlineAlert variant="conflict" title="Version conflict">
        This item was changed elsewhere.
        <template #action
          ><Button size="sm" variant="outline">{{ t('common.reload') }}</Button></template
        >
      </InlineAlert>
      <div class="flex flex-wrap gap-2">
        <Button
          variant="outline"
          @click="toast.trackSave(new Promise((resolve) => setTimeout(resolve, 800)))"
          >Saved</Button
        >
        <Button
          variant="outline"
          @click="
            toast.trackSave(
              new Promise((_, reject) => setTimeout(() => reject(new Error('x')), 800)),
            )
          "
          >Saving failed</Button
        >
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-states">
      <h2 id="ds-states" class="ds-heading">Empty states and loading</h2>
      <EmptyState
        kind="first-use"
        title="Create your first list"
        description="A list groups items."
      >
        <Button size="sm">{{ t('hierarchy.list.new') }}</Button>
      </EmptyState>
      <EmptyState
        kind="empty"
        :title="t('common.noItems')"
        description="Nothing to show for this filter."
      />
      <EmptyState
        kind="error"
        :title="t('common.loadFailed')"
        description="Check the connection, then try again."
      >
        <Button size="sm" variant="outline">{{ t('common.retry') }}</Button>
      </EmptyState>
      <EmptyState
        kind="source-missing"
        title="Source not found"
        description="The original resource was archived or deleted."
      />
      <SkeletonRow :count="3" />
    </section>
  </div>
</template>
