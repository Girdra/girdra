<script setup lang="ts">
import Modal from '@/components/ui/Modal.vue'
import FieldsManager from '@/components/views/lists/FieldsManager.vue'
import type { OrganizationField, OrganizationList } from '@/lib/api'

/** Configuration des champs d'une liste (« Configurer › Champs ») : liste, ajout, ordre, archivage. */
defineProps<{ open: boolean; list: OrganizationList; readonly: boolean }>()
const fields = defineModel<OrganizationField[]>('fields', { required: true })
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <Modal
    :open="open"
    title="Champs de la liste"
    :description="list.name"
    size="wide"
    @close="emit('close')"
  >
    <FieldsManager v-model:fields="fields" :list-id="list.id" :readonly="readonly" />
  </Modal>
</template>
