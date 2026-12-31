<script setup lang="ts">
import { Home, ShieldCheck } from '@lucide/vue'
import Card from '@/components/ui/Card.vue'

/** Cadre des pages accessibles sans session : connexion et choix du mot de passe. */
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
          Vos tâches, workspaces et projets au même endroit.
        </p>
        <p class="mt-4">
          Organisez votre travail dans des listes configurables et partagez les accès simplement.
        </p>
      </div>
      <p class="text-sm">Gestion privée et sécurisée</p>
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
          Accès limité au propriétaire et aux membres invités
        </p>
      </Card>
    </section>
  </main>
</template>
