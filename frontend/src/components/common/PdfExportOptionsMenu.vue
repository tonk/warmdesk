<template>
  <div ref="rootRef" class="pdf-opts" @keydown.esc.stop="close(true)">
    <button
      ref="toggleRef" type="button" class="ov-btn pdf-opts-toggle"
      :aria-expanded="String(open)" :aria-controls="panelId"
      @click="open ? close(false) : openPanel()"
    >
      {{ $t('timeTracking.pdf_export_options') }}<span class="pdf-opts-chevron" :class="{ open }" aria-hidden="true">›</span>
    </button>
    <div v-if="open" :id="panelId" class="pdf-opts-panel" role="group" :aria-label="$t('timeTracking.pdf_export_options')">
      <label class="pdf-opts-label" :for="panelId + '-font'">{{ $t('report.pdf_font') }}</label>
      <select :id="panelId + '-font'" v-model="pdfFont" class="form-input pdf-opts-select">
        <option v-for="f in PDF_FONTS" :key="f" :value="f">{{ fontLabel(f) }}</option>
      </select>
      <label class="pdf-opts-label" :for="panelId + '-lang'">{{ $t('report.pdf_lang') }}</label>
      <select :id="panelId + '-lang'" v-model="pdfLang" class="form-input pdf-opts-select">
        <option value="auto">{{ $t('report.pdf_lang_auto') }}</option>
        <option v-for="l in PDF_LANGS" :key="l" :value="l">{{ LANG_NAMES[l] }}</option>
      </select>
      <label class="pdf-opts-check">
        <input v-model="pdfShowPageNumbers" type="checkbox" />
        {{ $t('timeTracking.pdf_show_page_numbers') }}
      </label>
      <!-- Options of one particular export (e.g. the Norm PDF's content). -->
      <div v-if="$slots.default" class="pdf-opts-extra"><slot /></div>
    </div>
  </div>
</template>

<script setup>
import { ref, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePdfExportOptions, PDF_FONTS, PDF_LANGS } from '@/composables/usePdfExportOptions'

// The font / language / page-number options shared by all time-tracking PDF
// exports (see usePdfExportOptions), as a disclosure next to a PDF button.
const { t } = useI18n()
const { pdfFont, pdfLang, pdfShowPageNumbers } = usePdfExportOptions()

const LANG_NAMES = {
  en: 'English', nl: 'Nederlands', de: 'Deutsch', fr: 'Français', es: 'Español', da: 'Dansk',
  sv: 'Svenska', nb: 'Norsk', fi: 'Suomi', is: 'Íslenska', pt: 'Português', it: 'Italiano',
}
const FIXED_FONT_NAMES = { inter: 'Inter', roboto: 'Roboto', opensans: 'Open Sans', sourcecode: 'Source Code Pro' }
const fontLabel = (f) => FIXED_FONT_NAMES[f] || t('report.pdf_font_' + f)

let seq = 0
const panelId = `pdf-opts-${++seq}-${Math.random().toString(36).slice(2, 7)}`
const open = ref(false)
const rootRef = ref(null)
const toggleRef = ref(null)

function openPanel() {
  open.value = true
  nextTick(() => rootRef.value?.querySelector('.pdf-opts-panel select')?.focus())
}

function close(returnFocus) {
  if (!open.value) return
  open.value = false
  if (returnFocus) toggleRef.value?.focus()
}

function onDocPointer(e) {
  if (open.value && rootRef.value && !rootRef.value.contains(e.target)) close(false)
}
onMounted(() => document.addEventListener('mousedown', onDocPointer))
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocPointer))
</script>

<style scoped>
.pdf-opts { position: relative; display: inline-block; }
.pdf-opts-chevron { display: inline-block; margin-left: 0.3rem; transition: transform 0.15s; }
.pdf-opts-chevron.open { transform: rotate(90deg); }
.pdf-opts-panel {
  position: absolute; right: 0; top: calc(100% + 4px); z-index: 30;
  display: grid; grid-template-columns: auto 1fr; gap: 0.4rem 0.6rem; align-items: center;
  min-width: 18rem; padding: 0.75rem;
  background: var(--color-surface); color: var(--color-text);
  border: 1px solid var(--color-border); border-radius: var(--radius-sm);
  box-shadow: var(--shadow-md);
}
.pdf-opts-label { font-size: 0.85rem; }
.pdf-opts-select { min-width: 0; }
.pdf-opts-check { grid-column: 1 / -1; display: flex; gap: 0.4rem; align-items: center; font-size: 0.85rem; }
.pdf-opts-extra { grid-column: 1 / -1; border-top: 1px solid var(--color-border); padding-top: 0.5rem; }
</style>
