<template>
  <section class="ov-month" :aria-labelledby="headingId">
    <div class="ov-month-nav">
      <button type="button" class="ov-btn" @click="$emit('back')">&#8592; {{ $t('timeOverview.back_to_year') }}</button>
      <button
        type="button" class="ov-btn" :disabled="month.month <= 1"
        :aria-label="$t('timeOverview.prev_month')" @click="$emit('select', month.month - 1)"
      >&#9664;</button>
      <h3 :id="headingId" ref="headingRef" class="ov-h3 ov-month-title" tabindex="-1">{{ title }}</h3>
      <button
        type="button" class="ov-btn" :disabled="month.month >= 12"
        :aria-label="$t('timeOverview.next_month')" @click="$emit('select', month.month + 1)"
      >&#9654;</button>
    </div>

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.month_caption', { month: monthName(locale, month.month), year }) }}</caption>
        <thead>
          <tr>
            <th scope="col">{{ $t('timeOverview.date') }}</th>
            <th scope="col">{{ $t('timeOverview.norm') }}</th>
            <th scope="col">{{ $t('timeOverview.worked') }}</th>
            <th scope="col">{{ $t('timeOverview.of_which_travel') }}</th>
            <th scope="col">{{ $t('timeOverview.of_which_declarable') }}</th>
            <th scope="col">{{ $t(distanceKey('kilometres', unit)) }}</th>
            <th scope="col">{{ $t('timeOverview.sick') }}</th>
            <th scope="col">{{ $t('timeOverview.vacation') }}</th>
            <th scope="col">{{ $t('timeOverview.booked') }}</th>
            <th scope="col">{{ $t('timeOverview.diff') }}</th>
            <th scope="col" class="ov-left">{{ $t('timeOverview.remark') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in month.days" :key="d.date" :class="{ 'ov-day-free': d.weekend || d.holiday, 'ov-day-planned': d.planned }">
            <th scope="row" class="ov-left">
              {{ formatDate(d.date) }} <span class="ov-weekday">{{ weekdayName(locale, d.date) }}</span>
            </th>
            <td>{{ hm(d.norm_minutes) }}</td>
            <td>{{ hm(d.worked_minutes) }}</td>
            <td>{{ hm(d.travel_minutes) }}</td>
            <td>{{ hm(d.travel_declarable_minutes) }}</td>
            <td>{{ d.distance ? fmtKm(d.distance) : '' }}</td>
            <td>{{ hm(d.sick_minutes) }}</td>
            <td>{{ hm(d.vacation_minutes) }}</td>
            <td>{{ hm(d.booked_minutes) }}</td>
            <td :class="showDiff(d) ? diffClass(d.diff_minutes) : ''">{{ showDiff(d) ? fmtSignedHM(d.diff_minutes) : '' }}</td>
            <td class="ov-left ov-wrap">{{ remark(d) }}</td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
            <td>{{ fmtHM(month.norm_minutes) }}</td>
            <td>{{ fmtHM(month.worked_minutes) }}</td>
            <td>{{ fmtHM(month.travel_minutes) }}</td>
            <td>{{ fmtHM(month.travel_declarable_minutes) }}</td>
            <td>{{ fmtKm(month.distance) }}</td>
            <td>{{ fmtHM(month.sick_minutes) }}</td>
            <td>{{ fmtHM(month.vacation_minutes) }}</td>
            <td>{{ fmtHM(month.booked_minutes) }}</td>
            <td :class="diffClass(month.diff_minutes)">{{ fmtSignedHM(month.diff_minutes) }}</td>
            <td></td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<script setup>
import { computed, ref, watch, onMounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDateFormat } from '@/composables/useDateFormat'
import { fmtHM, fmtSignedHM, fmtKm, diffClass, monthName, weekdayName, distanceKey } from '@/utils/timeOverviewFormat'
import './overview.css'

// One month of the Norm overview per day (the API's months[].days).
const props = defineProps({
  month: { type: Object, required: true },
  year: { type: Number, required: true },
  holidayNames: { type: Object, default: () => ({}) },
  unit: { type: String, default: 'km' },
})
defineEmits(['back', 'select'])

const { t, locale } = useI18n()
const { formatDate } = useDateFormat()
const headingId = `ov-month-h-${Math.random().toString(36).slice(2, 8)}`
const headingRef = ref(null)

const title = computed(() => {
  const m = monthName(locale.value, props.month.month)
  return `${m.charAt(0).toUpperCase()}${m.slice(1)} ${props.year}`
})

// Empty instead of 0:00, so only what was booked stands out.
const hm = (m) => (m ? fmtHM(m) : '')
// A difference means something on a norm day or a day with bookings.
const showDiff = (d) => d.norm_day || d.booked_minutes > 0

function remark(d) {
  if (d.holiday) return props.holidayNames?.[d.date] || t('timeOverview.holiday')
  if (d.weekend) return t('timeOverview.weekend')
  return ''
}

// Move focus to the month heading when the detail opens or the month
// changes, so keyboard and screen-reader users land on the new content.
const focusHeading = () => nextTick(() => headingRef.value?.focus())
onMounted(focusHeading)
watch(() => props.month.month, focusHeading)
</script>

<style scoped>
.ov-month { display: flex; flex-direction: column; gap: 10px; }
.ov-month-nav { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.ov-month-title { min-width: 10em; text-align: center; font-size: 15px; }
.ov-month-title:focus { outline: none; }
.ov-month-title:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.ov-weekday { color: var(--color-text-muted); font-weight: 400; margin-left: 4px; }
.ov-day-free th, .ov-day-free td { background: var(--color-surface); }
.ov-day-planned th, .ov-day-planned td { color: var(--color-text-muted); }
</style>
