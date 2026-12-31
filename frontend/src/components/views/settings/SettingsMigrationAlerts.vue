<script lang="ts">
import { defineComponent } from 'vue'
import AttachmentPanel from '@/components/documents/AttachmentPanel.vue'
import Badge from '@/components/ui/Badge.vue'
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

const localBindings = {
  t,
  dateTime,
  euros,
  money,
  AttachmentPanel,
  Badge,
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
      <h3 class="font-semibold">{{ t('settings.alerts.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.alerts.hint') }}
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.migrationAlertsEnabled" type="checkbox" />{{
        t('settings.alerts.enable')
      }}</label
    >
    <template v-if="form.migrationAlertsEnabled">
      <div class="grid gap-4 md:grid-cols-2">
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.alerts.host') }}<Input v-model="form.smtpHost" required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.alerts.port')
          }}<Input v-model.number="form.smtpPort" type="number" min="1" max="65535" required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.alerts.user') }}<Input v-model="form.smtpUsername"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.alerts.sender')
          }}<Input
            v-model="form.smtpFrom"
            type="text"
            required
            placeholder="Girdra <noreply@girdra.example>"
          />
          <span class="font-normal text-muted-foreground">{{
            t('settings.alerts.senderHint')
          }}</span></label
        >
      </div>
      <div class="flex gap-4 text-sm">
        <label
          ><input v-model="form.smtpUseStartTls" type="checkbox" :disabled="form.smtpUseTls" />
          STARTTLS</label
        ><label
          ><input v-model="form.smtpUseTls" type="checkbox" :disabled="form.smtpUseStartTls" />
          {{ t('settings.alerts.implicitTls') }}</label
        >
      </div>
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.alerts.recipients')
        }}<textarea
          v-model="form.migrationAlertRecipients"
          rows="2"
          required
          class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
        />
      </label>
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">
          {{
            t('settings.alerts.password', {
              state: current.smtpPasswordConfigured
                ? t('common.yes').toLowerCase()
                : t('common.no').toLowerCase(),
            })
          }}
        </legend>
        <label class="flex gap-2 text-sm"
          ><input v-model="smtpSecret.mode" type="radio" value="keep" />{{
            t('common.keep')
          }}</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="smtpSecret.mode" type="radio" value="replace" />{{
            t('common.replace')
          }}</label
        ><Input
          v-if="smtpSecret.mode === 'replace'"
          v-model="smtpSecret.value"
          type="password"
          autocomplete="new-password"
          :aria-label="t('settings.alerts.newPassword')"
        />
      </fieldset>
    </template>
  </Card>
</template>
