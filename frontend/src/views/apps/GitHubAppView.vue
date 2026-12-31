<script setup lang="ts">
import { Pin, PinOff } from '@lucide/vue'
import { RouterLink, RouterView } from 'vue-router'
import Button from '@/components/ui/Button.vue'
import { useAppPins } from '@/composables/useAppPins'
import { findApp } from '@/lib/apps'

/**
 * App GitHub : le connecteur (autorisation, dépôts, listes de projection, reconnexion) et ses
 * fonctionnalités (pull requests, synchronisation des issues) réunis à une adresse. Chaque
 * section est une sous-adresse ; les données restent celles du connecteur et des projections.
 */
const app = findApp('github')!
const pins = useAppPins()
</script>

<template>
  <div class="mx-auto grid w-full max-w-6xl gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div class="flex min-w-0 items-center gap-3">
        <span
          class="grid size-10 shrink-0 place-items-center rounded-lg bg-hover text-ic-secondary"
          aria-hidden="true"
        >
          <component :is="app.icon" class="size-5" />
        </span>
        <div class="min-w-0">
          <nav aria-label="Fil d’Ariane" class="text-sm text-muted-foreground">
            <RouterLink to="/apps" class="hover:underline">Apps</RouterLink>
          </nav>
          <h2 class="text-2xl font-semibold">{{ app.name }}</h2>
          <p class="text-sm text-muted-foreground">{{ app.description }}</p>
        </div>
      </div>
      <Button
        type="button"
        variant="outline"
        :aria-pressed="pins.isPinned(app.id)"
        :disabled="pins.saving.value"
        @click="pins.toggle(app.id)"
      >
        <PinOff v-if="pins.isPinned(app.id)" class="size-4" aria-hidden="true" />
        <Pin v-else class="size-4" aria-hidden="true" />
        {{ pins.isPinned(app.id) ? 'Désépingler' : 'Épingler dans la barre' }}
      </Button>
    </header>

    <nav aria-label="Sections de l’app GitHub" class="flex gap-4 border-b border-line-subtle">
      <RouterLink
        v-for="section in app.sections"
        :key="section.id"
        :to="section.to"
        class="-mb-px border-b-2 border-transparent pb-2 text-sm font-medium text-fg-secondary hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
        active-class="border-foreground! text-foreground"
      >
        {{ section.label }}
      </RouterLink>
    </nav>

    <RouterView />
  </div>
</template>
