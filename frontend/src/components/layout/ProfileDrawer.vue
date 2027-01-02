<script setup lang="ts">
import { watch } from 'vue'
import { KeyRound, LogOut, Settings, Users } from '@/components/icons'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import LanguageField from '@/components/layout/LanguageField.vue'
import Button from '@/components/ui/Button.vue'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { useAppVersions } from '@/composables/useAppVersions'
import { t } from '@/i18n'
import { sourceUrl } from '@/lib/version'

/**
 * Profile drawer, opened from the profile of the sidebar or from the version of the top bar. It also
 * shows the running versions, to check that an update installed the expected web app and API.
 */
const open = defineModel<boolean>('open', { default: false })
defineProps<{ user: { name?: string; email?: string; picture?: string } | null }>()
const emit = defineEmits<{ signOut: [] }>()

const versions = useAppVersions()
// The API version changes with each update: read it each time the drawer opens.
watch(open, (value) => {
  if (value) void versions.load()
})
</script>

<template>
  <Sheet v-model:open="open">
    <SheetContent side="right" class="gap-0 p-0 sm:max-w-sm" data-testid="profile-drawer">
      <SheetHeader class="border-b p-4 pr-12">
        <SheetTitle>{{ t('profile.title') }}</SheetTitle>
        <SheetDescription class="truncate">
          {{ user?.name }}<template v-if="user?.email"> · {{ user.email }}</template>
        </SheetDescription>
      </SheetHeader>

      <div class="min-h-0 flex-1 space-y-5 overflow-y-auto p-4">
        <RouterLink
          to="/settings/account"
          data-testid="profile-account"
          class="flex h-10 items-center gap-2 rounded-lg border border-line-input px-3 text-sm font-medium text-fg-secondary hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          @click="open = false"
        >
          <KeyRound class="size-4" aria-hidden="true" />
          {{ t('profile.account') }}
        </RouterLink>
        <a
          href="/settings"
          data-testid="profile-settings"
          class="flex h-10 items-center gap-2 rounded-lg border border-line-input px-3 text-sm font-medium text-fg-secondary hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          @click="open = false"
        >
          <Settings class="size-4" aria-hidden="true" />
          {{ t('nav.settings.title') }}
        </a>
        <RouterLink
          to="/settings/members"
          data-testid="profile-household"
          class="flex h-10 items-center gap-2 rounded-lg border border-line-input px-3 text-sm font-medium text-fg-secondary hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          @click="open = false"
        >
          <Users class="size-4" aria-hidden="true" />
          {{ t('members.title') }}
        </RouterLink>

        <LanguageField />

        <section aria-labelledby="profile-version-title">
          <h3 id="profile-version-title" class="ds-overline mb-2 text-fg-tertiary">
            {{ t('common.version') }}
          </h3>
          <dl class="grid gap-2">
            <div class="flex items-center justify-between gap-3">
              <dt class="ds-body-sm text-fg-secondary">{{ t('profile.web') }}</dt>
              <dd class="ds-body-sm font-mono" data-testid="front-version">
                {{ versions.front }}
              </dd>
            </div>
            <div class="flex items-center justify-between gap-3">
              <dt class="ds-body-sm text-fg-secondary">{{ t('profile.api') }}</dt>
              <dd class="ds-body-sm font-mono" data-testid="api-version">
                <template v-if="versions.state.value === 'loading'">…</template>
                <template v-else-if="versions.api.value">{{ versions.api.value }}</template>
                <span v-else class="text-fg-tertiary">{{ t('common.unavailable') }}</span>
              </dd>
            </div>
          </dl>
          <InlineAlert v-if="versions.mismatch.value" variant="warning" class="mt-3">
            {{ t('profile.mismatch') }}
          </InlineAlert>
          <a
            :href="sourceUrl(versions.front)"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="source-code"
            class="ds-body-sm mt-1 inline-flex min-h-6 items-center text-fg-tertiary pointer-coarse:min-h-11 underline underline-offset-2 hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
            >{{ t('profile.sourceCode') }}</a
          >
        </section>
      </div>

      <div class="border-t p-4">
        <Button variant="outline" class="w-full" @click="emit('signOut')">
          <LogOut class="size-4" aria-hidden="true" />{{ t('nav.signOut') }}
        </Button>
      </div>
    </SheetContent>
  </Sheet>
</template>
