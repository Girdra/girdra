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
      <h3 class="font-semibold">{{ t('settings.storage.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.storage.hint') }}
      </p>
    </div>
    <p
      v-if="!form.objectStorageEnabled && current.localStorageWritable === false"
      role="alert"
      class="text-sm text-fg-danger"
    >
      {{ t('settings.storage.notWritable') }}
    </p>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.objectStorageEnabled" type="checkbox" />{{
        t('settings.storage.enable')
      }}</label
    >
    <p class="text-sm text-muted-foreground">
      {{ t('settings.storage.scopeHint') }}
    </p>
    <template v-if="form.objectStorageEnabled">
      <div class="grid gap-4 md:grid-cols-2">
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.storage.endpoint')
          }}<Input
            v-model="form.objectStorageEndpoint"
            required
            type="url"
            placeholder="https://s3.example.com"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.storage.region')
          }}<Input v-model="form.objectStorageRegion" required placeholder="us-east-1"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.storage.bucket') }}<Input v-model="form.objectStorageBucket" required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.storage.prefix')
          }}<Input v-model="form.objectStoragePrefix" placeholder="girdra"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >{{ t('settings.storage.accessKey')
          }}<Input v-model="form.objectStorageAccessKeyId" required autocomplete="off"
        /></label>
      </div>
      <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
        ><input v-model="form.objectStorageUsePathStyle" type="checkbox" />{{
          t('settings.storage.pathStyle')
        }}</label
      >
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">{{ t('settings.storage.secretKey') }}</legend>
        <p class="text-sm text-muted-foreground">
          {{
            t('settings.storage.keyState', {
              state: current.objectStorageSecretConfigured
                ? t('common.yes').toLowerCase()
                : t('common.no').toLowerCase(),
            })
          }}
        </p>
        <label class="flex gap-2 text-sm"
          ><input v-model="objectStorageSecret.mode" type="radio" value="keep" />{{
            t('settings.storage.keepKey')
          }}</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="objectStorageSecret.mode" type="radio" value="replace" />{{
            t('settings.storage.replaceKey')
          }}</label
        ><Input
          v-if="objectStorageSecret.mode === 'replace'"
          v-model="objectStorageSecret.value"
          type="password"
          autocomplete="new-password"
          :aria-label="t('settings.storage.newSecretKey')"
        />
      </fieldset>
    </template>
  </Card>
</template>
