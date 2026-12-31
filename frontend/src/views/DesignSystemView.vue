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

/** Planche des composants du design system, disponible en développement uniquement. */
const kinds = Object.keys(STATUS_KIND_LABEL) as StatusKind[]
const LONG = 'Préparer le dossier de demande de subvention pour la rénovation énergétique du toit'
const people = ['Ada Lovelace', 'Alan Turing', 'Grace Hopper', 'Linus Torvalds'].map((name) => ({
  name,
}))
const toast = useToast()
const editing = ref(false)
const title = ref('Isolation des combles')
</script>

<template>
  <div class="mx-auto grid max-w-4xl gap-8 p-6">
    <header>
      <h2 class="ds-title-lg">Design system</h2>
      <p class="ds-body text-fg-secondary">Composants métier — clair et sombre via le thème.</p>
    </header>

    <section class="grid gap-3" aria-labelledby="ds-types">
      <h2 id="ds-types" class="ds-heading">Types et statuts</h2>
      <div class="flex flex-wrap gap-2">
        <TypeChip name="Tâche" :icon="ListTodo" tone="blue" />
        <TypeChip name="Bug" :icon="Bug" tone="red" />
        <TypeChip name="Jalon" :icon="Rocket" tone="brand" />
        <TypeChip :name="LONG" :icon="ListTodo" tone="green" />
        <TypeChip name="Tâche" :icon="ListTodo" tone="blue" compact />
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
        <StatusPill label="Terminé" kind="done" tone="green" variant="dot" />
        <StatusPill label="Bloqué" kind="blocked" tone="red" variant="dot" />
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-small">
      <h2 id="ds-small" class="ds-heading">Priorité, personnes, compteurs, touches</h2>
      <div class="flex flex-wrap items-center gap-4">
        <PriorityFlag label="Urgente" level="urgent" />
        <PriorityFlag label="Haute" level="high" />
        <PriorityFlag label="Normale" level="normal" />
        <PriorityFlag label="Basse" level="low" />
        <PriorityFlag label="Haute" level="high" compact />
        <AvatarStack :people="people" />
        <CountBadge :count="4" tone="brand" />
        <CountBadge :count="240" />
        <span class="flex items-center gap-1"><Kbd>⌘</Kbd><Kbd>K</Kbd></span>
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-props">
      <h2 id="ds-props" class="ds-heading">Propriétés</h2>
      <div class="grid max-w-md gap-1 rounded-lg border p-3">
        <PropertyRow v-model:editing="editing" label="Titre">
          {{ title }}
          <template #editor="{ cancel }">
            <input
              v-model="title"
              aria-label="Titre"
              class="h-8 w-full rounded-md border border-line-input bg-surface px-2"
              @keydown.enter="editing = false"
              @keydown.esc="cancel"
            />
          </template>
        </PropertyRow>
        <PropertyRow label="Échéance" empty placeholder="Aucune échéance" />
        <PropertyRow label="Montant" error="Montant invalide">abc</PropertyRow>
        <PropertyRow :label="LONG" readonly>{{ LONG }}</PropertyRow>
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-alerts">
      <h2 id="ds-alerts" class="ds-heading">Messages et notifications</h2>
      <InlineAlert variant="info" title="Information">Les modèles sont partagés.</InlineAlert>
      <InlineAlert variant="success" title="Enregistré">Vos changements sont à jour.</InlineAlert>
      <InlineAlert variant="warning" title="Attention">Cette liste n’a pas de statut.</InlineAlert>
      <InlineAlert variant="error" title="Erreur">Impossible d’enregistrer.</InlineAlert>
      <InlineAlert variant="conflict" title="Conflit de version">
        Cet élément a été modifié ailleurs.
        <template #action><Button size="sm" variant="outline">Recharger</Button></template>
      </InlineAlert>
      <div class="flex flex-wrap gap-2">
        <Button
          variant="outline"
          @click="toast.trackSave(new Promise((resolve) => setTimeout(resolve, 800)))"
          >Enregistrement réussi</Button
        >
        <Button
          variant="outline"
          @click="
            toast.trackSave(
              new Promise((_, reject) => setTimeout(() => reject(new Error('x')), 800)),
            )
          "
          >Enregistrement en échec</Button
        >
      </div>
    </section>

    <section class="grid gap-3" aria-labelledby="ds-states">
      <h2 id="ds-states" class="ds-heading">États vides et chargement</h2>
      <EmptyState
        kind="first-use"
        title="Créez votre première liste"
        description="Une liste regroupe des éléments."
      >
        <Button size="sm">Nouvelle liste</Button>
      </EmptyState>
      <EmptyState
        kind="empty"
        title="Aucun élément"
        description="Rien à afficher pour ce filtre."
      />
      <EmptyState
        kind="error"
        title="Chargement impossible"
        description="Vérifiez la connexion puis réessayez."
      >
        <Button size="sm" variant="outline">Réessayer</Button>
      </EmptyState>
      <EmptyState
        kind="source-missing"
        title="Source introuvable"
        description="La ressource d’origine a été archivée ou supprimée."
      />
      <SkeletonRow :count="3" />
    </section>
  </div>
</template>
