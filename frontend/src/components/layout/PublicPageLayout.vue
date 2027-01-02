<script setup lang="ts">
import { Home, ShieldCheck } from '@/components/icons'
import Card from '@/components/ui/Card.vue'
import { t } from '@/i18n'

/** Frame of the pages reachable without a session: sign-in and password choice. */
defineProps<{ title: string; description: string }>()
</script>

<template>
  <main class="grid min-h-screen lg:grid-cols-2">
    <section
      class="hidden bg-primary p-12 text-primary-foreground lg:flex lg:flex-col lg:justify-between"
    >
      <div class="flex items-center gap-3 text-xl font-bold">
        <span class="grid size-10 place-items-center rounded-xl bg-white/15"><Home /></span>
        Girdra
      </div>
      <div>
        <p class="max-w-lg text-4xl font-semibold tracking-tight">
          {{ t('public.headline') }}
        </p>
        <p class="mt-4">
          {{ t('public.pitch') }}
        </p>
      </div>
      <p class="text-sm">{{ t('public.private') }}</p>
    </section>

    <section class="grid place-items-center p-5">
      <Card class="w-full max-w-md p-6 sm:p-8">
        <div class="mb-8">
          <div
            class="mb-5 grid size-12 place-items-center rounded-xl bg-primary text-primary-foreground lg:hidden"
          >
            <Home />
          </div>
          <h1 class="text-2xl font-semibold">{{ title }}</h1>
          <p class="mt-2 text-sm text-muted-foreground">{{ description }}</p>
        </div>
        <slot />
        <p class="mt-6 flex items-center justify-center gap-2 text-xs text-muted-foreground">
          <ShieldCheck class="size-4" />
          {{ t('public.invited') }}
        </p>
      </Card>
    </section>
  </main>
</template>
