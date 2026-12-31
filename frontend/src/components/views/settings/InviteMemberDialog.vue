<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { INVITABLE_ROLES } from '@/lib/household'
import type { HouseholdInviteInput } from '@/types/api'
import { t } from '@/i18n'

/** Invitation of a member: email address and role. */
const props = defineProps<{ open: boolean; busy?: boolean; error?: string }>()
const emit = defineEmits<{ close: []; submit: [input: HouseholdInviteInput] }>()

const form = reactive<HouseholdInviteInput>({ email: '', role: 'member' })
const touched = ref(false)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    Object.assign(form, { email: '', role: 'member' })
    touched.value = false
  },
)

const validEmail = (value: string) => /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(value.trim())

function submit() {
  touched.value = true
  if (!validEmail(form.email)) return
  emit('submit', { ...form, email: form.email.trim() })
}
</script>

<template>
  <Modal
    :open="open"
    :title="t('invite.title')"
    :description="t('invite.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <div class="space-y-1.5">
        <label for="invite-email" class="ds-body-sm font-medium">{{
          t('common.emailAddress')
        }}</label>
        <Input
          id="invite-email"
          v-model="form.email"
          type="email"
          :placeholder="t('invite.emailPlaceholder')"
          required
          :aria-invalid="touched && !validEmail(form.email)"
        />
        <p
          v-if="touched && !validEmail(form.email)"
          class="ds-caption text-destructive"
          role="alert"
        >
          {{ t('invite.emailInvalid') }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label for="invite-role" class="ds-body-sm font-medium">{{ t('common.role') }}</label>
        <SelectField
          id="invite-role"
          :model-value="form.role"
          :options="INVITABLE_ROLES.map(({ value, label }) => ({ value, label }))"
          :aria-label="t('common.role')"
          @update:model-value="form.role = $event as HouseholdInviteInput['role']"
        />
        <p class="ds-caption text-fg-secondary">
          {{ INVITABLE_ROLES.find((role) => role.value === form.role)?.description }}
        </p>
      </div>

      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>

      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" @click="emit('close')">{{
          t('common.cancel')
        }}</Button>
        <Button type="submit" :disabled="busy">{{ t('invite.submit') }}</Button>
      </div>
    </form>
  </Modal>
</template>
