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

const localBindings = {
  t,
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
      <h3 class="font-semibold">{{ t('settings.webPush.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.webPush.hint') }}
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.webPushEnabled" type="checkbox" />{{
        t('settings.webPush.enable')
      }}</label
    >
    <template v-if="form.webPushEnabled">
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.webPush.subject')
        }}<Input
          v-model="form.webPushSubject"
          required
          placeholder="mailto:notifications@girdra.example"
        /><span class="font-normal text-muted-foreground">{{
          t('settings.webPush.subjectHint')
        }}</span></label
      >
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.webPush.publicKey')
        }}<Input
          v-model="form.webPushPublicKey"
          required
          autocomplete="off"
          :placeholder="t('settings.webPush.publicKeyPlaceholder')"
      /></label>
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">{{ t('settings.webPush.privateKey') }}</legend>
        <p class="text-sm text-muted-foreground">
          {{
            t('settings.storage.keyState', {
              state: current.webPushPrivateKeyConfigured
                ? t('common.yes').toLowerCase()
                : t('common.no').toLowerCase(),
            })
          }}
        </p>
        <label class="flex gap-2 text-sm"
          ><input v-model="webPushSecret.mode" type="radio" value="keep" />{{
            t('settings.storage.keepKey')
          }}</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="webPushSecret.mode" type="radio" value="replace" />{{
            t('settings.storage.replaceKey')
          }}</label
        ><Input
          v-if="webPushSecret.mode === 'replace'"
          v-model="webPushSecret.value"
          type="password"
          autocomplete="new-password"
          :aria-label="t('settings.webPush.newPrivateKey')"
        />
      </fieldset>
    </template>
  </Card>
</template>
