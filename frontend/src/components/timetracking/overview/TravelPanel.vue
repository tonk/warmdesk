<template>
  <div class="ov-panel">
    <dl class="ov-cards" :aria-label="$t(distanceKey('odometer_title', unit))">
      <div class="ov-card"><dt>{{ $t('timeOverview.odometer_start_short') }}</dt><dd>{{ data.odometer_start != null ? fmtKm(data.odometer_start) : '–' }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.odometer_end_short') }}</dt><dd>{{ data.odometer_end != null ? fmtKm(data.odometer_end) : '–' }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.odometer_total', { unit }) }}</dt><dd>{{ data.total_km != null ? fmtKm(data.total_km) : '–' }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.odometer_business', { unit }) }}</dt><dd>{{ fmtKm(data.business_km) }}</dd></div>
      <div class="ov-card"><dt>{{ $t('timeOverview.odometer_private', { unit }) }}</dt><dd :class="data.private_km < 0 ? 'diff-neg' : ''">{{ data.private_km != null ? fmtKm(data.private_km) : '–' }}</dd></div>
    </dl>
    <p v-if="data.private_km == null" class="ov-muted" role="status">{{ $t(distanceKey('odometer_missing', unit)) }}</p>
    <p v-else-if="data.private_km < 0" class="ov-warn" role="status">{{ $t(distanceKey('odometer_negative', unit)) }}</p>

    <form class="odo-form" @submit.prevent="save">
      <div class="ov-field">
        <label for="ov-odo-start">{{ $t('timeOverview.odometer_start_label', { year: data.year, unit }) }}</label>
        <input id="ov-odo-start" v-model="start" class="ov-input" type="number" min="0" max="100000000" step="0.1" inputmode="decimal" />
      </div>
      <fieldset class="odo-changes">
        <legend>{{ $t('timeOverview.odometer_changes') }}</legend>
        <div v-for="(ch, i) in changes" :key="ch.key" class="odo-change" role="group" :aria-label="$t('timeOverview.odometer_change_n', { n: i + 1 })">
          <div class="ov-field">
            <span aria-hidden="true">{{ $t('timeOverview.odometer_change_date') }}</span>
            <DatePicker v-model="ch.date" :label="$t('timeOverview.odometer_change_date')" />
          </div>
          <div class="ov-field">
            <label :for="'ov-odo-old-' + ch.key">{{ $t('timeOverview.odometer_old_end', { unit }) }}</label>
            <input :id="'ov-odo-old-' + ch.key" v-model="ch.old_end" class="ov-input" type="number" min="0" max="100000000" step="0.1" inputmode="decimal" />
          </div>
          <div class="ov-field">
            <label :for="'ov-odo-new-' + ch.key">{{ $t('timeOverview.odometer_new_start', { unit }) }}</label>
            <input :id="'ov-odo-new-' + ch.key" v-model="ch.new_start" class="ov-input" type="number" min="0" max="100000000" step="0.1" inputmode="decimal" />
          </div>
          <button type="button" class="ov-btn odo-remove" :aria-label="$t('timeOverview.odometer_change_remove', { n: i + 1 })" @click="changes.splice(i, 1)">✕</button>
        </div>
        <button type="button" class="ov-btn" :disabled="changes.length >= 20" @click="addChange">{{ $t('timeOverview.odometer_change_add') }}</button>
      </fieldset>
      <div class="ov-field">
        <label for="ov-odo-end">{{ $t('timeOverview.odometer_end_label', { year: data.year, unit }) }}</label>
        <input id="ov-odo-end" v-model="end" class="ov-input" type="number" min="0" max="100000000" step="0.1" inputmode="decimal" />
      </div>
      <div class="ov-field ov-check">
        <input id="ov-odo-all" v-model="allEntries" type="checkbox" />
        <label for="ov-odo-all">{{ $t(distanceKey('odometer_all_entries', unit)) }}</label>
      </div>
      <p v-if="invalid" class="ov-error" role="alert">{{ $t('timeOverview.odometer_change_invalid', { year: data.year }) }}</p>
      <div class="odo-actions">
        <button v-if="data.suggested_odometer_start != null && data.odometer_start == null" type="button" class="ov-btn" @click="start = data.suggested_odometer_start">{{ $t('timeOverview.odometer_use_prev', { km: fmtKm(data.suggested_odometer_start), unit }) }}</button>
        <button type="submit" class="ov-btn ov-btn-primary" :disabled="saving">{{ $t('common.save') }}</button>
      </div>
    </form>

    <div v-if="data.odometer_cars?.length" class="ov-table-wrap">
      <table class="ov-table odo-cars">
        <caption>{{ $t('timeOverview.odometer_cars') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.odometer_from') }}</th>
          <th scope="col" class="ov-left">{{ $t('timeOverview.odometer_to') }}</th>
          <th scope="col">{{ $t('timeOverview.odometer_car_start') }}</th>
          <th scope="col">{{ $t('timeOverview.odometer_car_end') }}</th>
          <th scope="col">{{ $t('timeOverview.odometer_driven', { unit }) }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="(c, i) in data.odometer_cars" :key="i">
            <th scope="row" class="ov-left">{{ formatDate(c.from) }}</th>
            <td class="ov-left">{{ formatDate(c.to) }}</td>
            <td>{{ c.start != null ? fmtKm(c.start) : '–' }}</td>
            <td>{{ c.end != null ? fmtKm(c.end) : '–' }}</td>
            <td>{{ c.km != null ? fmtKm(c.km) : '–' }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <template v-if="data.net">
      <dl class="ov-cards" :aria-label="$t('timeOverview.net_booked')">
        <div class="ov-card"><dt>{{ $t('timeOverview.total_time') }}</dt><dd>{{ fmtHM(data.total.total_minutes) }}</dd></div>
        <div class="ov-card"><dt>{{ $t('timeOverview.own_time') }}</dt><dd>{{ fmtHM(data.total.own_minutes) }}</dd></div>
        <div class="ov-card"><dt>{{ $t('timeOverview.declarable') }}</dt><dd>{{ fmtHM(data.total.declarable_minutes) }}</dd></div>
        <div class="ov-card"><dt>{{ $t('timeOverview.booked') }}</dt><dd>{{ fmtHM(data.net.booked_minutes) }}</dd></div>
        <div class="ov-card"><dt>{{ $t('timeOverview.net_booked') }}</dt><dd>{{ fmtHM(data.net.net_booked_minutes) }}</dd></div>
        <div class="ov-card"><dt>{{ $t('timeOverview.net_diff') }}</dt><dd :class="diffClass(data.net.net_diff_minutes)">{{ fmtSignedHM(data.net.net_diff_minutes) }}</dd></div>
      </dl>
      <p class="ov-muted">{{ $t('timeOverview.net_booked_note') }} {{ $t('timeOverview.net_diff_note') }}</p>
    </template>

    <p v-if="data.entries_without_distance > 0" class="ov-warn" role="status">{{ $t('timeOverview.no_distance_warning', { n: data.entries_without_distance }) }}</p>

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_by_direction') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.direction') }}</th>
          <th v-for="c in cols" :key="c.key" scope="col">{{ c.label }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="r in directionRows" :key="r.key">
            <th scope="row" class="ov-left">{{ r.label }}</th>
            <td v-for="c in cols" :key="c.key">{{ c.fmt(r.acc[c.key]) }}</td>
          </tr>
        </tbody>
        <tfoot><tr>
          <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
          <td v-for="c in cols" :key="c.key">{{ c.fmt(c.key === 'days' ? data.total_days : data.total[c.key]) }}</td>
        </tr></tfoot>
      </table>
    </div>

    <TravelMonthDetail
      v-if="selectedMonth"
      :month="selectedMonth" :year="data.year" :unit="unit" :with-net="!!data.net"
      @back="closeMonth" @select="openMonth"
    />
    <div v-else class="ov-table-wrap">
      <p v-if="data.months?.[0]?.per_day" class="ov-muted">{{ $t('timeOverview.month_hint') }}</p>
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_by_month') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.month') }}</th>
          <th v-for="c in cols" :key="c.key" scope="col">{{ c.label }}</th>
          <template v-if="data.net">
            <th scope="col">{{ $t('timeOverview.net_booked') }}</th>
            <th scope="col">{{ $t('timeOverview.net_diff') }}</th>
          </template>
        </tr></thead>
        <tbody>
          <tr v-for="m in data.months" :key="m.month">
            <th scope="row" class="ov-left">
              <button
                v-if="m.per_day"
                :ref="(el) => setMonthButton(m.month, el)"
                type="button" class="ov-link ov-month-link"
                :aria-label="$t('timeOverview.open_month', { month: monthName(locale, m.month) })"
                @click="openMonth(m.month)"
              >{{ monthName(locale, m.month) }}</button>
              <template v-else>{{ monthName(locale, m.month) }}</template>
            </th>
            <td v-for="c in cols" :key="c.key">{{ c.fmt(m[c.key]) }}</td>
            <template v-if="data.net">
              <td>{{ fmtHM(m.net_booked_minutes) }}</td>
              <td :class="diffClass(m.net_diff_minutes)">{{ fmtSignedHM(m.net_diff_minutes) }}</td>
            </template>
          </tr>
        </tbody>
        <tfoot><tr>
          <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
          <td v-for="c in cols" :key="c.key">{{ c.fmt(c.key === 'days' ? data.total_days : data.total[c.key]) }}</td>
          <template v-if="data.net">
            <td>{{ fmtHM(data.net.net_booked_minutes) }}</td>
            <td :class="diffClass(data.net.net_diff_minutes)">{{ fmtSignedHM(data.net.net_diff_minutes) }}</td>
          </template>
        </tr></tfoot>
      </table>
    </div>

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_by_customer') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.customer') }}</th>
          <th v-for="c in cols" :key="c.key" scope="col">{{ c.label }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="(r, i) in data.by_customer" :key="r.customer_id ?? 'none-' + i">
            <th scope="row" class="ov-left">{{ r.customer || $t('timeOverview.no_customer') }}</th>
            <td v-for="c in cols" :key="c.key">{{ c.fmt(r[c.key]) }}</td>
          </tr>
          <tr v-if="!data.by_customer.length"><td :colspan="cols.length + 1" class="ov-left ov-muted">{{ $t('timeOverview.no_travel') }}</td></tr>
        </tbody>
      </table>
    </div>

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_by_route') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.route') }}</th>
          <th scope="col">{{ $t('timeOverview.customer') }}</th>
          <th v-for="c in cols" :key="c.key" scope="col">{{ c.label }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="(r, i) in data.by_route" :key="i">
            <th scope="row" class="ov-left ov-wrap">{{ r.route }}</th>
            <td class="ov-left">{{ r.customer || '' }}</td>
            <td v-for="c in cols" :key="c.key">{{ c.fmt(r[c.key]) }}</td>
          </tr>
          <tr v-if="!data.by_route.length"><td :colspan="cols.length + 2" class="ov-left ov-muted">{{ $t('timeOverview.no_travel') }}</td></tr>
        </tbody>
      </table>
    </div>
    <p class="ov-days">{{ $t('timeOverview.days_note', { n: data.total_days }) }}</p>
  </div>
</template>

<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { fmtHM, fmtSignedHM, fmtKm, diffClass, monthName, distanceKey } from '@/utils/timeOverviewFormat'
import TravelMonthDetail from './TravelMonthDetail.vue'
import DatePicker from '@/components/common/DatePicker.vue'
import { useDateFormat } from '@/composables/useDateFormat'
import './overview.css'

const props = defineProps({
  data: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  // Distance unit label ('km' | 'mi'); distances are stored as entered.
  unit: { type: String, default: 'km' },
})
// 'save-odometer' carries { odometer_start, odometer_end } (number or null to
// clear) and odometer_changes, the car changes of the year.
const emit = defineEmits(['save-odometer'])
const { t, locale } = useI18n()
const { formatDate } = useDateFormat()

const start = ref(props.data.odometer_start ?? '')
const end = ref(props.data.odometer_end ?? '')
const allEntries = ref(!!props.data.business_km_all_entries)
watch(() => [props.data.odometer_start, props.data.odometer_end, props.data.business_km_all_entries], ([a, b, c]) => { start.value = a ?? ''; end.value = b ?? ''; allEntries.value = !!c })

let changeKey = 0
const toRows = (list) => (list || []).map((c) => ({ key: ++changeKey, date: c.date, old_end: c.old_end ?? '', new_start: c.new_start ?? '' }))
const changes = ref(toRows(props.data.odometer_changes))
const invalid = ref(false)
watch(() => props.data.odometer_changes, (list) => { changes.value = toRows(list); invalid.value = false })
function addChange() {
  changes.value.push({ key: ++changeKey, date: null, old_end: '', new_start: '' })
}

function toNum(v) {
  const raw = String(v ?? '').trim().replace(',', '.')
  const n = parseFloat(raw)
  return raw === '' || !Number.isFinite(n) ? null : n
}
function save() {
  const odometerStart = toNum(start.value)
  const odometerEnd = toNum(end.value)
  const list = changes.value
    .map((c) => ({ date: c.date || '', old_end: toNum(c.old_end), new_start: toNum(c.new_start) }))
    .sort((a, b) => a.date.localeCompare(b.date))
  // Each car runs from its start reading to the old_end of the next change.
  const froms = [odometerStart, ...list.map((c) => c.new_start)]
  const tos = [...list.map((c) => c.old_end), odometerEnd]
  invalid.value = list.length > 0 && (
    list.some((c) => !c.date.startsWith(`${props.data.year}-`)) ||
    froms.some((from, i) => from != null && tos[i] != null && tos[i] < from))
  if (invalid.value) return
  emit('save-odometer', { odometer_start: odometerStart, odometer_end: odometerEnd, odometer_changes: list, business_km_all_entries: allEntries.value })
}

// The month shown per day (1–12), or 0 for the month table.
const monthNo = ref(0)
const selectedMonth = computed(() =>
  monthNo.value ? props.data.months?.find((m) => m.month === monthNo.value && m.per_day) || null : null)
const monthButtons = {}
const setMonthButton = (month, el) => { if (el) monthButtons[month] = el }
function openMonth(month) {
  if (month >= 1 && month <= 12) monthNo.value = month
}
// Back to the month table, with focus on the month that was open.
function closeMonth() {
  const last = monthNo.value
  monthNo.value = 0
  nextTick(() => monthButtons[last]?.focus())
}

// Per-row days are shown inside a row's own scope only; totals use data.total_days.
const cols = computed(() => [
  { key: 'entries', label: t('timeOverview.entries'), fmt: (v) => v ?? 0 },
  { key: 'days', label: t('timeOverview.days'), fmt: (v) => v ?? 0 },
  { key: 'total_minutes', label: t('timeOverview.total_time'), fmt: fmtHM },
  { key: 'own_minutes', label: t('timeOverview.own_time'), fmt: fmtHM },
  { key: 'declarable_minutes', label: t('timeOverview.declarable'), fmt: fmtHM },
  { key: 'distance', label: t('timeOverview.distance_km', { unit: props.unit }), fmt: fmtKm },
])
const directionRows = computed(() => [
  { key: 'out', label: t('timeOverview.dir_out'), acc: props.data.out },
  { key: 'back', label: t('timeOverview.dir_back'), acc: props.data.back },
  { key: 'none', label: t('timeOverview.dir_none'), acc: props.data.no_direction },
])
</script>

<style scoped>
.odo-form { max-width: 720px; }
.odo-changes { border: 1px solid var(--color-border); border-radius: 8px; padding: 8px 12px; margin: 0 0 12px; color: var(--color-text); }
.odo-changes legend { font-weight: 600; font-size: 13px; padding: 0 6px; }
.odo-change { display: flex; flex-wrap: wrap; gap: 10px; align-items: flex-end; }
.odo-remove { margin-bottom: 12px; }
.ov-month-link { font-weight: 600; text-decoration: none; }
.ov-month-link:hover { text-decoration: underline; }
.odo-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
</style>
