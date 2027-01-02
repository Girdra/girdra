<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Archive, Download, Eye, FileText, Pencil, RotateCcw, Upload } from '@/components/icons'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import { api } from '@/lib/api'
import type { Attachment, AttachmentOwner } from '@/types/api'
import { t } from '@/i18n'
import { formatNumber } from '@/i18n/format'

const props = defineProps<{
  owner: AttachmentOwner
  parentVersion: number
  disabled?: boolean
}>()
const emit = defineEmits<{ changed: [] }>()

const attachments = ref<Attachment[]>([])
const loading = ref(false)
const uploading = ref(false)
const error = ref('')
const input = ref<HTMLInputElement | null>(null)
const preview = ref<Attachment | null>(null)
const previewURL = ref('')
const previewLoading = ref(false)
const previewError = ref('')
const downloadingId = ref('')
const dragging = ref(false)
const renamingId = ref('')
const renameValue = ref('')
const activeAttachments = computed(() => attachments.value.filter((item) => !item.archivedAt))

async function load() {
  loading.value = true
  error.value = ''
  try {
    attachments.value = await api.attachments(props.owner)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('attachments.loadFailed')
  } finally {
    loading.value = false
  }
}

function chooseFile() {
  input.value?.click()
}

function clearPreviewURL() {
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
}

async function openPreview(item: Attachment) {
  clearPreviewURL()
  preview.value = item
  previewError.value = ''
  previewLoading.value = true
  try {
    const content = await api.attachmentContent(item.id)
    if (preview.value?.id === item.id) previewURL.value = URL.createObjectURL(content)
  } catch (cause) {
    if (preview.value?.id === item.id) {
      previewError.value = cause instanceof Error ? cause.message : t('attachments.previewFailed')
    }
  } finally {
    if (preview.value?.id === item.id) previewLoading.value = false
  }
}

function closePreview() {
  preview.value = null
  previewError.value = ''
  previewLoading.value = false
  clearPreviewURL()
}

async function download(item: Attachment) {
  downloadingId.value = item.id
  error.value = ''
  try {
    const content = await api.attachmentContent(item.id)
    const url = URL.createObjectURL(content)
    const link = document.createElement('a')
    link.href = url
    link.download = item.originalFilename
    document.body.append(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('attachments.downloadFailed')
  } finally {
    downloadingId.value = ''
  }
}

async function uploadFile(file?: File) {
  if (!file || uploading.value || props.disabled) return
  if (file.size > 25 * 1024 * 1024) {
    error.value = t('attachments.tooLarge')
    return
  }
  if (
    !['application/pdf', 'image/jpeg', 'image/png', 'image/webp', 'image/gif'].includes(file.type)
  ) {
    error.value = t('attachments.formats')
    return
  }
  uploading.value = true
  error.value = ''
  try {
    await api.uploadAttachment(props.owner, props.parentVersion, file)
    emit('changed')
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('attachments.uploadFailed')
  } finally {
    uploading.value = false
  }
}

function onFileInput(event: Event) {
  const target = event.target as HTMLInputElement
  void uploadFile(target.files?.[0])
  target.value = ''
}

function onDrop(event: DragEvent) {
  dragging.value = false
  void uploadFile(event.dataTransfer?.files[0])
}

function beginRename(item: Attachment) {
  renamingId.value = item.id
  renameValue.value = item.originalFilename
}

function saveRename(item: Attachment) {
  const name = renameValue.value.trim()
  if (!name || name === item.originalFilename) {
    renamingId.value = ''
    return
  }
  void rename(item, name)
}
async function rename(item: Attachment, filename: string) {
  try {
    await api.renameAttachment(item.id, filename, item.version)
    renamingId.value = ''
    emit('changed')
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('attachments.renameFailed')
  }
}

async function archive(item: Attachment) {
  error.value = ''
  try {
    if (item.archivedAt) await api.restoreAttachment(item.id, item.version)
    else await api.archiveAttachment(item.id, item.version)
    emit('changed')
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('attachments.updateFailed')
  }
}

function image(item: Attachment) {
  return item.contentType.startsWith('image/')
}
function formatSize(size: number) {
  return formatNumber(size / (1024 * 1024), {
    maximumFractionDigits: 1,
    style: 'unit',
    unit: 'megabyte',
    unitDisplay: 'narrow',
  })
}

watch(() => JSON.stringify(props.owner), load)
onMounted(load)
onUnmounted(closePreview)
</script>

<template>
  <section :aria-label="t('attachments.title')" class="grid gap-2 rounded-lg border p-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <p class="text-sm font-medium">{{ t('attachments.title') }}</p>
        <p class="text-xs text-muted-foreground">
          {{ t('attachments.summary', { count: activeAttachments.length }) }}
        </p>
      </div>
      <Button
        type="button"
        size="sm"
        variant="outline"
        :disabled="disabled || uploading"
        @click="chooseFile"
        ><Upload class="size-3" />{{
          uploading ? t('attachments.uploading') : t('attachments.attach')
        }}</Button
      >
      <input
        ref="input"
        class="sr-only"
        type="file"
        accept="application/pdf,image/jpeg,image/png,image/webp,image/gif"
        :aria-label="t('attachments.choose')"
        @change="onFileInput"
      />
    </div>
    <button
      type="button"
      class="grid min-h-20 place-items-center rounded-md border border-dashed p-3 text-xs text-muted-foreground hover:bg-muted"
      :class="dragging && 'border-primary bg-primary/5'"
      :disabled="disabled || uploading"
      @dragenter.prevent="dragging = true"
      @dragover.prevent
      @dragleave.prevent="dragging = false"
      @drop.prevent="onDrop"
      @click="chooseFile"
    >
      {{ uploading ? t('attachments.uploading') : t('attachments.drop') }}
    </button>
    <p v-if="error" role="alert" class="rounded bg-destructive/10 p-2 text-xs text-destructive">
      {{ error }}
    </p>
    <p v-else-if="loading" class="text-xs text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="!attachments.length" class="text-xs text-muted-foreground">
      {{ t('attachments.empty') }}
    </p>
    <ul v-else class="grid gap-1">
      <li
        v-for="item in attachments"
        :key="item.id"
        :class="[
          'flex min-w-0 items-center gap-2 rounded p-1.5 text-sm',
          item.archivedAt && 'opacity-50',
        ]"
      >
        <FileText class="size-4 shrink-0 text-muted-foreground" />
        <template v-if="renamingId === item.id">
          <input
            v-model="renameValue"
            class="min-w-0 flex-1 rounded border px-2 py-1"
            :aria-label="t('attachments.newName', { name: item.originalFilename })"
            @keydown.enter.prevent="saveRename(item)"
          />
          <Button size="sm" variant="outline" @click="saveRename(item)">{{
            t('common.save')
          }}</Button>
        </template>
        <span v-else class="min-w-0 flex-1 truncate" :title="item.originalFilename">{{
          item.originalFilename
        }}</span>
        <span class="hidden shrink-0 text-xs text-muted-foreground sm:inline">{{
          formatSize(item.sizeBytes)
        }}</span>
        <div class="flex shrink-0 items-center">
          <Button
            v-if="!item.archivedAt"
            type="button"
            size="icon"
            variant="ghost"
            :aria-label="t('attachments.preview', { name: item.originalFilename })"
            @click="openPreview(item)"
            ><Eye class="size-4"
          /></Button>
          <Button
            v-if="!item.archivedAt"
            type="button"
            size="icon"
            variant="ghost"
            :aria-label="t('attachments.download', { name: item.originalFilename })"
            :disabled="downloadingId === item.id"
            @click="download(item)"
            ><Download class="size-4"
          /></Button>
          <Button
            v-if="!item.archivedAt"
            type="button"
            size="icon"
            variant="ghost"
            :aria-label="t('attachments.rename', { name: item.originalFilename })"
            @click="beginRename(item)"
            ><Pencil class="size-4"
          /></Button>
          <Button
            type="button"
            size="icon"
            variant="ghost"
            :aria-label="item.archivedAt ? t('attachments.restore') : t('attachments.archive')"
            @click="archive(item)"
            ><RotateCcw v-if="item.archivedAt" class="size-4" /><Archive v-else class="size-4"
          /></Button>
        </div>
      </li>
    </ul>
    <Modal
      :open="!!preview"
      stacked
      :title="preview?.originalFilename ?? t('attachments.document')"
      @close="closePreview"
    >
      <div v-if="preview" class="min-h-[60vh]">
        <p v-if="previewLoading" class="p-6 text-center text-sm text-muted-foreground">
          {{ t('attachments.previewLoading') }}
        </p>
        <p v-else-if="previewError" role="alert" class="p-6 text-center text-sm text-destructive">
          {{ previewError }}
        </p>
        <img
          v-else-if="image(preview)"
          :src="previewURL"
          :alt="preview.originalFilename"
          class="mx-auto max-h-[70vh] max-w-full object-contain"
        />
        <iframe
          v-else-if="preview.contentType === 'application/pdf'"
          :src="previewURL"
          :title="preview.originalFilename"
          class="h-[70vh] w-full rounded border"
        />
        <div
          v-else-if="!previewLoading && !previewError"
          class="grid min-h-48 place-items-center gap-3 text-center text-sm text-muted-foreground"
        >
          <FileText class="size-10" />
          <p>{{ t('attachments.previewUnsupported') }}</p>
          <Button type="button" variant="outline" @click="download(preview)">
            {{ t('attachments.downloadInTab') }}
          </Button>
        </div>
      </div>
    </Modal>
  </section>
</template>
