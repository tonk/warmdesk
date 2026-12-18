<template>
  <section class="ov-month" :aria-labelledby="headingId">
    <OverviewMonthNav
      :month="month.month" :year="year" :heading-id="headingId"
      @back="$emit('back')" @select="(m) => $emit('select', m)"
    />

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_month_caption', { month: monthName(locale, month.month), year }) }}</caption>
        <thead>
          <tr>
            <th scope="col">{{ $t('timeOverview.date') }}</th>
            <th scope="col" class="ov-left">{{ $t('timeOverview.route') }}</th>
            <th scope="col" class="ov-left">{{ $t('timeOverview.customer') }}</th>
            <th scope="col">{{ $t('timeOverview.entries') }}</th>
            <th scope="col">{{ $t('timeOverview.total_time') }}</th>
            <th scope="col">{{ $t('timeOverview.own_time') }}</th>
            <th scope="col">{{ $t('timeOverview.declarable') }}</th>
            <th scope="col">{{ $t('timeOverview.distance_km', { unit }) }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in month.per_day" :key="d.date">
            <th scope="row" class="ov-left">
              {{ formatDate(d.date) }} <span class="ov-weekday">{{ weekdayName(locale, d.date) }}</span>
            </th>
            <td class="ov-left ov-wrap">{{ routes(d) }}</td>
            <td class="ov-left ov-wrap">{{ (d.customers || []).join(', ') }}</td>
            <td>{{ d.entries || '' }}</td>
            <td>{{ hm(d.total_minutes) }}</td>
            <td>{{ hm(d.own_minutes) }}</td>
            <td>{{ hm(d.declarable_minutes) }}</td>
            <td>{{ d.distance ? fmtKm(d.distance) : '' }}</td>
          </tr>
          <tr v-if="!month.per_day.length">
            <td colspan="8" class="ov-left ov-muted">{{ $t('timeOverview.no_travel_month', { month: monthName(locale, month.month) }) }}</td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
            <td></td>
            <td></td>
            <td>{{ month.entries }}</td>
            <td>{{ fmtHM(month.total_minutes) }}</td>
            <td>{{ fmtHM(month.own_minutes) }}</td>
            <td>{{ fmtHM(month.declarable_minutes) }}</td>
            <td>{{ fmtKm(month.distance) }}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { useDateFormat } from '@/composables/useDateFormat'
import { fmtHM, fmtKm, monthName, weekdayName } from '@/utils/timeOverviewFormat'
import OverviewMonthNav from './OverviewMonthNav.vue'
import './overview.css'

// One month of the Travel overview: the days with travel or kilometres
// (the API's months[].per_day).
defineProps({
  month: { type: Object, required: true },
  year: { type: Number, required: true },
  unit: { type: String, default: 'km' },
})
defineEmits(['back', 'select'])

const { t, locale } = useI18n()
const { formatDate } = useDateFormat()
const headingId = `ov-tmonth-h-${Math.random().toString(36).slice(2, 8)}`

const hm = (m) => (m ? fmtHM(m) : '')
const dirLabel = { out: 'timeOverview.dir_out', back: 'timeOverview.dir_back' }

// Each route once, with its directions: "Route (Outbound, Return)"; a
// route without direction stays bare.
function routes(d) {
  const byRoute = new Map()
  for (const r of d.routes || []) {
    if (!byRoute.has(r.route)) byRoute.set(r.route, [])
    if (dirLabel[r.direction]) byRoute.get(r.route).push(t(dirLabel[r.direction]))
  }
  return [...byRoute].map(([route, dirs]) => (dirs.length ? `${route} (${dirs.join(', ')})` : route)).join('; ')
}
</script>

<style scoped>
.ov-month { display: flex; flex-direction: column; gap: 10px; }
.ov-weekday { color: var(--color-text-muted); font-weight: 400; margin-left: 4px; }
</style>
