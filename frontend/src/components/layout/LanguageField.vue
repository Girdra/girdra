<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { activeLanguage, chooseLanguage, t } from '@/i18n'
import { LANGUAGES, type Language } from '@/i18n/languages'

/** Language of the interface, stored in this browser. Nothing is shown while there is only one. */
const props = withDefaults(defineProps<{ languages?: readonly Language[] }>(), {
  languages: () => LANGUAGES,
})
</script>

<template>
  <div v-if="props.languages.length > 1">
    <label for="interface-language" class="ds-overline mb-2 block text-fg-tertiary">
      {{ t('profile.language') }}
    </label>
    <SelectField
      id="interface-language"
      :model-value="activeLanguage()"
      :options="props.languages.map(({ code, name }) => ({ value: code, label: name }))"
      @update:model-value="chooseLanguage"
    />
  </div>
</template>
