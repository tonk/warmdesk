<template>
  <div class="ov-panel">
    <dl class="ov-cards">
      <div class="ov-card"><dt>{{ $t('timeOverview.norm') }}</dt><dd>{{ fmtHM(data.total.norm_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.booked') }}</dt><dd>{{ fmtHM(data.total.booked_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.net_booked') }}</dt><dd>{{ fmtHM(netBooked(data.total)) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.diff') }}</dt><dd :class="diffClass(data.total.diff_minutes)">{{ fmtSignedHM(data.total.diff_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.net_diff') }}</dt><dd :class="diffClass(netDiff(data.total))">{{ fmtSignedHM(netDiff(data.total)) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.norm_to_date') }}</dt><dd>{{ fmtHM(data.norm_to_date_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.booked_to_date') }}</dt><dd>{{ fmtHM(data.booked_to_date_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.diff_to_date') }}</dt><dd :class="diffClass(data.diff_to_date_minutes)">{{ fmtSignedHM(data.diff_to_date_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.planned') }}</dt><dd>{{ fmtHM(data.planned_minutes) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.days') }}</dt><dd>{{ data.total_days }}</dd></div>
    </dl>
    <p class="ov-muted">{{ $t('timeOverview.norm_basis', { hours: data.hours_per_week, perDay: fmtHM(data.norm_minutes_per_day), days: minutesToDays(data.total.vacation_minutes, data.norm_minutes_per_day) }) }}</p>
    <p class="ov-muted">{{ $t('timeOverview.net_booked_note') }} {{ $t('timeOverview.net_diff_note') }}</p>

    <NormMonthDetail
      v-if="selectedMonth"
      :month="selectedMonth" :year="data.year" :holiday-names="data.holiday_names" :unit="unit"
      @back="closeMonth" @select="openMonth"
    />
    <template v-else>
      <p v-if="data.months?.[0]?.days" class="ov-muted">{{ $t('timeOverview.month_hint') }}</p>
      <div class="ov-table-wrap">
        <table class="ov-table">
          <caption>{{ $t('timeOverview.norm_caption', { year: data.year }) }}</caption>
          <thead>
            <tr>
              <th scope="col">{{ $t('timeOverview.month') }}</th>
              <th scope="col">{{ $t('timeOverview.norm_days') }}</th>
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
              <th scope="col">{{ $t('timeOverview.booked_days') }}</th>
              <th scope="col">{{ $t('timeOverview.unbooked_norm_days') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="m in data.months" :key="m.month">
              <th scope="row" class="ov-left">
                <button
                  v-if="m.days"
                  :ref="(el) => setMonthButton(m.month, el)"
                  type="button" class="ov-link ov-month-link"
                  :aria-label="$t('timeOverview.open_month', { month: monthName(locale, m.month) })"
                  @click="openMonth(m.month)"
                >{{ monthName(locale, m.month) }}</button>
                <template v-else>{{ monthName(locale, m.month) }}</template>
              </th>
              <td>{{ m.norm_days }}</td>
              <td>{{ fmtHM(m.norm_minutes) }}</td>
              <td>{{ fmtHM(m.worked_minutes) }}</td>
              <td>{{ fmtHM(m.travel_minutes) }}</td>
              <td>{{ fmtHM(m.travel_declarable_minutes) }}</td>
              <td>{{ fmtKm(m.distance) }}</td>
              <td>{{ fmtHM(m.sick_minutes) }}</td>
              <td>{{ fmtHM(m.vacation_minutes) }}</td>
              <td>{{ fmtHM(m.booked_minutes) }}</td>
              <td>{{ fmtHM(netBooked(m)) }}</td>
              <td :class="diffClass(m.diff_minutes)">{{ fmtSignedHM(m.diff_minutes) }}</td>
              <td :class="diffClass(netDiff(m))">{{ fmtSignedHM(netDiff(m)) }}</td>
              <td>{{ m.booked_days }}</td>
              <td>{{ m.unbooked_norm_days }}</td>
            </tr>
          </tbody>
          <tfoot>
            <tr>
              <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
              <td>{{ data.total.norm_days }}</td>
              <td>{{ fmtHM(data.total.norm_minutes) }}</td>
              <td>{{ fmtHM(data.total.worked_minutes) }}</td>
              <td>{{ fmtHM(data.total.travel_minutes) }}</td>
              <td>{{ fmtHM(data.total.travel_declarable_minutes) }}</td>
              <td>{{ fmtKm(data.total.distance) }}</td>
              <td>{{ fmtHM(data.total.sick_minutes) }}</td>
              <td>{{ fmtHM(data.total.vacation_minutes) }}</td>
              <td>{{ fmtHM(data.total.booked_minutes) }}</td>
              <td>{{ fmtHM(netBooked(data.total)) }}</td>
              <td :class="diffClass(data.total.diff_minutes)">{{ fmtSignedHM(data.total.diff_minutes) }}</td>
              <td :class="diffClass(netDiff(data.total))">{{ fmtSignedHM(netDiff(data.total)) }}</td>
              <td>{{ data.total_days }}</td>
              <td>{{ data.total.unbooked_norm_days }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </template>
    <p class="ov-days">{{ $t('timeOverview.days_note', { n: data.total_days }) }}</p>
    <p v-if="data.total.past_unbooked_norm_days > 0" class="ov-warn">{{ $t('timeOverview.past_unbooked', { n: data.total.past_unbooked_norm_days }) }}</p>

    <section :aria-label="$t('timeOverview.holidays_used')">
      <h3 class="ov-h3">{{ $t('timeOverview.holidays_used') }}</h3>
      <p v-if="!data.holiday_weekdays.length" class="ov-muted">{{ $t('timeOverview.no_holidays') }}</p>
      <ul v-else class="ov-holidays">
        <li
          v-for="d in data.holiday_weekdays"
          :key="d"
          class="ov-holiday"
          tabindex="0"
          :aria-describedby="'ov-hol-' + d"
        >
          {{ formatDate(d) }}
          <span :id="'ov-hol-' + d" class="ov-holiday-tip" role="tooltip">{{ holidayTip(d) }}</span>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup>
import { ref, computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDateFormat } from '@/composables/useDateFormat'
import { fmtHM, fmtSignedHM, fmtKm, diffClass, monthName, weekdayName, minutesToDays, distanceKey, netBooked, netDiff } from '@/utils/timeOverviewFormat'
import NormMonthDetail from './NormMonthDetail.vue'
import './overview.css'

const props = defineProps({
  data: { type: Object, required: true },
  // Distance unit label ('km' | 'mi'); distances are stored as entered.
  unit: { type: String, default: 'km' },
})
const { locale } = useI18n()
const { formatDate } = useDateFormat()

// The month shown per day (1–12), or 0 for the year table.
const monthNo = ref(0)
const selectedMonth = computed(() =>
  monthNo.value ? props.data.months?.find((m) => m.month === monthNo.value && m.days) || null : null)
const monthButtons = {}
const setMonthButton = (month, el) => { if (el) monthButtons[month] = el }

function openMonth(month) {
  if (month >= 1 && month <= 12) monthNo.value = month
}

// Back to the year table, with focus on the month that was open.
function closeMonth() {
  const last = monthNo.value
  monthNo.value = 0
  nextTick(() => monthButtons[last]?.focus())
}

// "Monday · Koningsdag": the weekday in the UI language plus the
// description of the holiday entry (only the weekday when it has none).
function holidayTip(date) {
  const weekday = weekdayName(locale.value, date)
  const name = props.data.holiday_names?.[date]
  return name ? `${weekday} · ${name}` : weekday
}
</script>

<style scoped>
.ov-month-link { font-weight: 600; text-decoration: none; }
.ov-month-link:hover { text-decoration: underline; }
.ov-holidays { display: flex; flex-wrap: wrap; gap: 6px; list-style: none; padding: 0; margin: 6px 0 0; }
.ov-holidays li { background: var(--color-surface); border: 1px solid var(--color-border); border-radius: 12px; padding: 2px 10px; font-size: 12px; color: var(--color-text); }
.ov-holiday { position: relative; cursor: default; }
.ov-holiday:focus { outline: none; }
.ov-holiday:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.ov-holiday-tip {
  position: absolute;
  top: calc(100% + 6px);
  left: 50%;
  transform: translateX(-50%);
  z-index: 50;
  width: max-content;
  max-width: 240px;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.35;
  color: var(--color-text);
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  box-shadow: var(--shadow-md);
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transition: opacity 0.12s ease, visibility 0.12s;
}
.ov-holiday:hover .ov-holiday-tip,
.ov-holiday:focus-visible .ov-holiday-tip {
  opacity: 1;
  visibility: visible;
}
</style>
