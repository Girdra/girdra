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
import { t } from '@/i18n'
import { formatDate } from '@/i18n/format'
import { serverMessage } from '@/lib/api/messages'

const localBindings = {
  t,
  formatDate,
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
  <Card class="flex flex-wrap items-center justify-between gap-3 p-4 text-sm"
    ><div>
      <p>
        {{
          t('settings.submit.versions', { saved: current.version, active: current.activeVersion })
        }}
      </p>
      <p class="text-muted-foreground">
        {{ t('settings.submit.updated', { date: formatDate(current.updatedAt) }) }}
      </p>
      <p v-if="current.refresh.error" class="text-destructive">
        {{ serverMessage(current.refresh.errorDetail, current.refresh.error) }}
      </p>
    </div>
    <Button type="submit" class="min-h-11 w-full sm:w-auto" :disabled="saving"
      ><Save class="size-4" />{{
        saving ? t('settings.submit.applying') : t('common.save')
      }}</Button
    ></Card
  >
</template>
