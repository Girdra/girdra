<script setup lang="ts">
import PasskeysCard from '@/components/views/settings/PasskeysCard.vue'
import PasswordCard from '@/components/views/settings/PasswordCard.vue'
import { useAuth } from '@/composables/useAuth'

/** Moyens de connexion de la personne connectée, quel que soit son rôle. */
const { user } = useAuth()
</script>

<template>
  <div class="mx-auto grid w-full max-w-3xl grid-cols-[minmax(0,1fr)] gap-4">
    <p class="ds-body-sm text-fg-secondary">Connecté avec {{ user?.email }}.</p>
    <PasswordCard />
    <PasskeysCard />
  </div>
</template>
