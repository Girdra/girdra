<script setup lang="ts">
import { onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'

/** Removal of the sample items added with the starter content. Hidden when there are none. */
const count = ref(0)
const busy = ref(false)
const error = ref('')
const success = ref('')

const items = (value: number) => `${value} sample item${value === 1 ? '' : 's'}`

async function remove() {
  if (busy.value || !window.confirm(`Remove ${items(count.value)}? Items you changed are kept.`))
    return
  busy.value = true
  error.value = ''
  try {
    const { removed, kept } = await api.removeSampleData()
    count.value = 0
    success.value =
      `${items(removed)} moved to the archives.` +
      (kept ? ` ${items(kept)} kept because you changed or completed them.` : '')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'The sample data could not be removed.'
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  try {
    count.value = (await api.sampleData()).items
  } catch {
    error.value = 'The sample data could not be loaded.'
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
      <h2 class="font-semibold">Sample data</h2>
      <p v-if="count" class="text-sm text-muted-foreground">
        This instance started with example items. Remove them when you no longer need them: the
        items you added, changed or commented stay in place.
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
      {{ busy ? 'Removing…' : 'Remove sample data' }}
    </Button>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <InlineAlert v-if="success" variant="success">{{ success }}</InlineAlert>
  </Card>
</template>
