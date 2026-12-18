import { describe, it, expect, beforeEach } from 'vitest'
import { nextTick } from 'vue'
import { usePdfExportOptions, pdfOptionParams, _resetPdfExportOptions } from '../usePdfExportOptions'

beforeEach(() => {
  localStorage.clear()
  _resetPdfExportOptions()
})

describe('usePdfExportOptions', () => {
  it('defaults to Inter, the UI language and page numbers', () => {
    expect(pdfOptionParams()).toEqual({ font: 'inter', lang: 'auto', show_page_numbers: '1' })
  })

  it('reads and persists the existing localStorage keys', async () => {
    localStorage.setItem('timeTracking.pdfFont', 'freemono')
    localStorage.setItem('timeTracking.pdfShowPageNumbers', '0')
    _resetPdfExportOptions()
    const { pdfFont, pdfLang, pdfShowPageNumbers } = usePdfExportOptions()
    expect(pdfFont.value).toBe('freemono')
    expect(pdfShowPageNumbers.value).toBe(false)

    pdfLang.value = 'fi'
    pdfShowPageNumbers.value = true
    await nextTick()
    expect(localStorage.getItem('timeTracking.pdfLang')).toBe('fi')
    expect(localStorage.getItem('timeTracking.pdfShowPageNumbers')).toBe('1')
  })

  it('is shared: a change in one place is seen everywhere', () => {
    usePdfExportOptions().pdfFont.value = 'roboto'
    expect(usePdfExportOptions().pdfFont.value).toBe('roboto')
    expect(pdfOptionParams().font).toBe('roboto')
  })
})
