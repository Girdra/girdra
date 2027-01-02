<script lang="ts">
import { defineComponent } from 'vue'
import { RefreshCw } from '@/components/icons'
import Button from '@/components/ui/Button.vue'
import { useInjectedViewContext } from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'
import { t } from '@/i18n'

export default defineComponent({
  components: {
    Button,
    RefreshCw,
  },
  setup() {
    return { t, ...useInjectedViewContext(settingsViewKey) }
  },
})
</script>

<template>
  <header class="mb-6 flex flex-wrap items-end justify-between gap-4">
    <div>
      <p class="text-sm text-muted-foreground">{{ t('settings.header.eyebrow') }}</p>
      <h2 class="mt-1 text-2xl font-semibold">{{ t('settings.header.title') }}</h2>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <RouterLink
        to="/settings/members"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('members.title') }}</RouterLink
      >
      <RouterLink
        to="/settings/types"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('settings.itemTypes.title') }}</RouterLink
      >
      <RouterLink
        to="/settings/applications"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('links.applications') }}</RouterLink
      >
      <RouterLink
        to="/settings/templates"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('settings.itemTemplates.title') }}</RouterLink
      >
      <RouterLink
        to="/settings/connectors"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('settings.connectors.title') }}</RouterLink
      >
      <RouterLink
        to="/settings/automations"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >{{ t('automation.title') }}</RouterLink
      >
      <Button variant="outline" :disabled="loading" @click="load"
        ><RefreshCw class="size-4" />{{ t('common.reload') }}</Button
      >
    </div>
  </header>
  <p
    v-if="error"
    role="alert"
    class="mb-4 rounded-lg bg-destructive/10 p-3 text-sm text-destructive"
  >
    {{ error }}
  </p>
  <p v-if="success" role="status" class="mb-4 rounded-lg bg-primary/10 p-3 text-sm text-primary">
    {{ success }}
  </p>
  <div v-if="loading" class="h-96 animate-pulse rounded-xl bg-muted" />
</template>
