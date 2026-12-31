<script setup lang="ts">
import { Pin, PinOff } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { useAppPins } from '@/composables/useAppPins'
import { APPS } from '@/lib/apps'

/** Catalogue des apps, à son adresse : même contenu que le menu « Apps » du rail. */
const pins = useAppPins()
</script>

<template>
  <div class="mx-auto grid w-full max-w-4xl gap-4">
    <header>
      <h2 class="text-2xl font-semibold">Apps</h2>
      <p class="text-sm text-muted-foreground">
        Les apps intégrées réunissent un connecteur et ses fonctionnalités. Épinglez-les pour les
        retrouver dans la barre latérale.
      </p>
    </header>
    <InlineAlert v-if="pins.error.value" variant="error" title="Apps">{{
      pins.error.value
    }}</InlineAlert>
    <ul class="grid gap-3 sm:grid-cols-2">
      <li v-for="app in APPS" :key="app.id">
        <Card class="flex items-start gap-3 p-4">
          <span
            class="grid size-10 shrink-0 place-items-center rounded-lg bg-hover text-ic-secondary"
            aria-hidden="true"
          >
            <component :is="app.icon" class="size-5" />
          </span>
          <div class="grid min-w-0 flex-1 gap-2">
            <div>
              <RouterLink :to="app.to" class="font-semibold hover:underline">{{
                app.name
              }}</RouterLink>
              <p class="text-sm text-muted-foreground">{{ app.description }}</p>
            </div>
            <div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                :aria-label="
                  pins.isPinned(app.id)
                    ? `Désépingler ${app.name} de la barre latérale`
                    : `Épingler ${app.name} dans la barre latérale`
                "
                :aria-pressed="pins.isPinned(app.id)"
                :disabled="pins.saving.value"
                @click="pins.toggle(app.id)"
              >
                <PinOff v-if="pins.isPinned(app.id)" class="size-4" aria-hidden="true" />
                <Pin v-else class="size-4" aria-hidden="true" />
                {{ pins.isPinned(app.id) ? 'Désépingler' : 'Épingler' }}
              </Button>
            </div>
          </div>
        </Card>
      </li>
    </ul>
  </div>
</template>
