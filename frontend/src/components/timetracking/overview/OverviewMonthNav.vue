<template>
  <div class="ov-month-nav">
    <button type="button" class="ov-btn" @click="$emit('back')">&#8592; {{ $t('timeOverview.back_to_year') }}</button>
    <button
      type="button" class="ov-btn" :disabled="month <= 1"
      :aria-label="$t('timeOverview.prev_month')" @click="$emit('select', month - 1)"
    >&#9664;</button>
    <h3 :id="headingId" ref="headingRef" class="ov-h3 ov-month-title" tabindex="-1">{{ title }}</h3>
    <button
      type="button" class="ov-btn" :disabled="month >= 12"
      :aria-label="$t('timeOverview.next_month')" @click="$emit('select', month + 1)"
    >&#9654;</button>
  </div>
</template>

<script setup>
import { computed, ref, watch, onMounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { monthName } from '@/utils/timeOverviewFormat'

// Heading and navigation of a month-per-day view of the overview: back to
// the year, previous / next month. The heading takes the focus when the
// view opens and when the month changes, so keyboard and screen-reader
// users land on the new content.
const props = defineProps({
  month: { type: Number, required: true },
  year: { type: Number, required: true },
  headingId: { type: String, required: true },
})
defineEmits(['back', 'select'])

const { locale } = useI18n()
const headingRef = ref(null)
const title = computed(() => {
  const m = monthName(locale.value, props.month)
  return `${m.charAt(0).toUpperCase()}${m.slice(1)} ${props.year}`
})

const focusHeading = () => nextTick(() => headingRef.value?.focus())
onMounted(focusHeading)
watch(() => props.month, focusHeading)
</script>

<style scoped>
.ov-month-nav { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.ov-month-title { min-width: 10em; text-align: center; font-size: 15px; }
.ov-month-title:focus { outline: none; }
.ov-month-title:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
</style>
