<script setup lang="ts">
import Modal from '@/components/ui/Modal.vue'
import FieldsManager from '@/components/views/lists/FieldsManager.vue'
import type { OrganizationField, OrganizationList } from '@/lib/api'
import { t } from '@/i18n'

/**
 * Configuration of the fields of a list (“Configure › Fields”): list, addition, order, archiving.
 */
defineProps<{ open: boolean; list: OrganizationList; readonly: boolean }>()
const fields = defineModel<OrganizationField[]>('fields', { required: true })
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <Modal
    :open="open"
    :title="t('field.ofList')"
    :description="list.name"
    size="wide"
    @close="emit('close')"
  >
    <FieldsManager v-model:fields="fields" :list-id="list.id" :readonly="readonly" />
  </Modal>
</template>
