<script lang="ts">
import { defineComponent } from 'vue'
import AttachmentPanel from '@/components/documents/AttachmentPanel.vue'
import Badge from '@/components/ui/Badge.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { dateTime, euros, money } from '@/lib/utils'
import {
  createInjectedViewBindings,
  lucideComponents,
  useInjectedViewContext,
} from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'

const localBindings = {
  dateTime,
  euros,
  money,
  AttachmentPanel,
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
}

export default defineComponent({
  components: {
    ...lucideComponents,
    AttachmentPanel,
    Badge,
    Button,
    Card,
    EmptyState,
    Input,
    Modal,
  },
  setup() {
    const context = useInjectedViewContext(settingsViewKey)
    return createInjectedViewBindings(localBindings, context)
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Stockage des documents</h3>
      <p class="text-sm text-muted-foreground">
        Par défaut, les fichiers sont enregistrés sur le disque du serveur. Incluez ce dossier dans
        vos sauvegardes.
      </p>
    </div>
    <p
      v-if="!form.objectStorageEnabled && current.localStorageWritable === false"
      role="alert"
      class="text-sm text-fg-danger"
    >
      Le dossier des fichiers n’est pas accessible en écriture : l’ajout de documents échouera.
      Vérifiez le volume et ses droits, ou utilisez un stockage S3.
    </p>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.objectStorageEnabled" type="checkbox" />Utiliser un stockage objet
      compatible S3</label
    >
    <p class="text-sm text-muted-foreground">
      Ce choix concerne les nouveaux fichiers. Les anciens restent lisibles là où ils se trouvent, à
      condition de conserver les réglages S3 s’ils y sont enregistrés.
    </p>
    <template v-if="form.objectStorageEnabled">
      <div class="grid gap-4 md:grid-cols-2">
        <label class="grid gap-1.5 text-sm font-medium"
          >Endpoint S3<Input
            v-model="form.objectStorageEndpoint"
            required
            type="url"
            placeholder="https://s3.example.com"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Région S3<Input v-model="form.objectStorageRegion" required placeholder="us-east-1"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Bucket<Input v-model="form.objectStorageBucket" required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Préfixe des objets<Input v-model="form.objectStoragePrefix" placeholder="girdra"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Clé d’accès<Input v-model="form.objectStorageAccessKeyId" required autocomplete="off"
        /></label>
      </div>
      <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
        ><input v-model="form.objectStorageUsePathStyle" type="checkbox" />Utiliser l’adressage par
        chemin (requis par certains fournisseurs)</label
      >
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">Clé secrète S3</legend>
        <p class="text-sm text-muted-foreground">
          Clé actuellement configurée :
          {{ current.objectStorageSecretConfigured ? 'oui' : 'non' }}.
        </p>
        <label class="flex gap-2 text-sm"
          ><input v-model="objectStorageSecret.mode" type="radio" value="keep" />Conserver la clé
          configurée</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="objectStorageSecret.mode" type="radio" value="replace" />Remplacer la
          clé</label
        ><Input
          v-if="objectStorageSecret.mode === 'replace'"
          v-model="objectStorageSecret.value"
          type="password"
          autocomplete="new-password"
          aria-label="Nouvelle clé secrète S3"
        />
      </fieldset>
    </template>
  </Card>
</template>
