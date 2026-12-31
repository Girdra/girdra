<script setup lang="ts">
import { onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'

/** Removal of the sample items added with the starter content. Hidden when there are none. */
const count = ref(0)
const busy = ref(false)
const error = ref('')
const success = ref('')

async function remove() {
  if (busy.value || !window.confirm(t('sampleData.confirm', { count: count.value }))) return
  busy.value = true
  error.value = ''
  try {
    const { removed, kept } = await api.removeSampleData()
    count.value = 0
    success.value = [
      t('sampleData.removed', { count: removed }),
      ...(kept ? [t('sampleData.kept', { count: kept })] : []),
    ].join(' ')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('sampleData.removeFailed')
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  try {
    count.value = (await api.sampleData()).items
  } catch {
    error.value = t('sampleData.loadFailed')
  }
})
</script>

<template>
  <Card
    v-if="count || error || success"
    class="grid min-w-0 gap-4 p-4 sm:p-6"
    data-testid="sample-data-card"
  >
    <div>
      <h2 class="font-semibold">{{ t('sampleData.title') }}</h2>
      <p v-if="count" class="text-sm text-muted-foreground">
        {{ t('sampleData.description') }}
      </p>
    </div>
    <Button
      v-if="count"
      type="button"
      variant="outline"
      class="w-full sm:w-auto sm:justify-self-start"
      :disabled="busy"
      @click="remove"
    >
      {{ busy ? t('sampleData.removing') : t('sampleData.remove') }}
    </Button>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <InlineAlert v-if="success" variant="success">{{ success }}</InlineAlert>
  </Card>
</template>
