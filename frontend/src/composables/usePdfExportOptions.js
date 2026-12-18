import { ref, watch } from 'vue'

// PDF export options shared by every time-tracking PDF export (report, chart,
// grid, invoice and the Overview tab), so a font, language or page-number
// choice made in one place applies to all of them. The refs are module-level
// singletons persisted under the localStorage keys TimeTrackingView has always
// used, so existing choices carry over.
const KEYS = {
  font: 'timeTracking.pdfFont',
  lang: 'timeTracking.pdfLang',
  pageNumbers: 'timeTracking.pdfShowPageNumbers',
}

export const PDF_FONTS = ['inter', 'roboto', 'opensans', 'sourcecode', 'freesans', 'freeserif', 'freemono']
export const PDF_LANGS = ['en', 'nl', 'de', 'fr', 'es', 'da', 'sv', 'nb', 'fi', 'is', 'pt', 'it']

let state = null

function create() {
  const pdfFont = ref(localStorage.getItem(KEYS.font) || 'inter')
  const pdfLang = ref(localStorage.getItem(KEYS.lang) || 'auto')
  const pdfShowPageNumbers = ref(localStorage.getItem(KEYS.pageNumbers) !== '0')
  watch(pdfFont, (v) => localStorage.setItem(KEYS.font, v))
  watch(pdfLang, (v) => localStorage.setItem(KEYS.lang, v))
  watch(pdfShowPageNumbers, (v) => localStorage.setItem(KEYS.pageNumbers, v ? '1' : '0'))
  return { pdfFont, pdfLang, pdfShowPageNumbers }
}

export function usePdfExportOptions() {
  if (!state) state = create()
  return state
}

/** The query parameters these options add to a PDF export request. */
export function pdfOptionParams() {
  const { pdfFont, pdfLang, pdfShowPageNumbers } = usePdfExportOptions()
  return { font: pdfFont.value, lang: pdfLang.value, show_page_numbers: pdfShowPageNumbers.value ? '1' : '0' }
}

// For tests: forget the singleton so it is re-read from localStorage.
export function _resetPdfExportOptions() {
  state = null
}
