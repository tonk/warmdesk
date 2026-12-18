<template>
  <section class="ov-month" :aria-labelledby="headingId">
    <OverviewMonthNav
      :month="month.month" :year="year" :heading-id="headingId"
      @back="$emit('back')" @select="(m) => $emit('select', m)"
    />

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
            <th scope="col">{{ $t('timeOverview.net_booked') }}</th>
            <th scope="col">{{ $t('timeOverview.diff') }}</th>
            <th scope="col">{{ $t('timeOverview.net_diff') }}</th>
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
            <td>{{ hm(netBooked(d)) }}</td>
            <td :class="showDiff(d) ? diffClass(d.diff_minutes) : ''">{{ showDiff(d) ? fmtSignedHM(d.diff_minutes) : '' }}</td>
            <td :class="showDiff(d) ? diffClass(netDiff(d)) : ''">{{ showDiff(d) ? fmtSignedHM(netDiff(d)) : '' }}</td>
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
            <td>{{ fmtHM(netBooked(month)) }}</td>
            <td :class="diffClass(month.diff_minutes)">{{ fmtSignedHM(month.diff_minutes) }}</td>
            <td :class="diffClass(netDiff(month))">{{ fmtSignedHM(netDiff(month)) }}</td>
            <td></td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { useDateFormat } from '@/composables/useDateFormat'
import { fmtHM, fmtSignedHM, fmtKm, diffClass, monthName, weekdayName, distanceKey, netBooked, netDiff } from '@/utils/timeOverviewFormat'
import OverviewMonthNav from './OverviewMonthNav.vue'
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

// Empty instead of 0:00, so only what was booked stands out.
const hm = (m) => (m ? fmtHM(m) : '')
// A difference means something on a norm day or a day with bookings.
const showDiff = (d) => d.norm_day || d.booked_minutes > 0

function remark(d) {
  if (d.holiday) return props.holidayNames?.[d.date] || t('timeOverview.holiday')
  if (d.weekend) return t('timeOverview.weekend')
  return ''
}
</script>

<style scoped>
.ov-month { display: flex; flex-direction: column; gap: 10px; }
.ov-weekday { color: var(--color-text-muted); font-weight: 400; margin-left: 4px; }
.ov-day-free th, .ov-day-free td { background: var(--color-surface); }
.ov-day-planned th, .ov-day-planned td { color: var(--color-text-muted); }
</style>
