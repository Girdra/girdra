import { ref, type Ref } from 'vue'
import {
  api,
  ApiError,
  type FieldInput,
  type OrganizationField,
  type OrganizationList,
} from '@/lib/api'
import { fieldColumn } from '@/lib/customFields'
import type { ViewState } from '@/lib/listViews'
import { t } from '@/i18n'

/** Adds a custom field from the control bar or the table. */
export function useFieldCreation(deps: {
  list: () => OrganizationList
  fields: Ref<OrganizationField[]>
  viewState: Ref<ViewState>
}) {
  const { fields, viewState } = deps
  const newFieldOpen = ref(false)
  const newFieldBusy = ref(false)
  const newFieldError = ref('')
  async function createField(input: FieldInput) {
    newFieldBusy.value = true
    newFieldError.value = ''
    try {
      const created = await api.createOrganizationField(deps.list().id, {
        ...input,
        order: fields.value.length + 1,
      })
      fields.value = [...fields.value, created]
      viewState.value = {
        ...viewState.value,
        columns: [...viewState.value.columns, fieldColumn(created.id)],
      }
      newFieldOpen.value = false
    } catch (cause) {
      newFieldError.value = cause instanceof ApiError ? cause.message : t('field.createFailed')
    } finally {
      newFieldBusy.value = false
    }
  }

  return { newFieldOpen, newFieldBusy, newFieldError, createField }
}
