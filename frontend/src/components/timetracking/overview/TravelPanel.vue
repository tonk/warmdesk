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
      <div class="ov-field">
        <label for="ov-odo-end">{{ $t('timeOverview.odometer_end_label', { year: data.year, unit }) }}</label>
        <input id="ov-odo-end" v-model="end" class="ov-input" type="number" min="0" max="100000000" step="0.1" inputmode="decimal" />
      </div>
      <div class="ov-field ov-check">
        <input id="ov-odo-all" v-model="allEntries" type="checkbox" />
        <label for="ov-odo-all">{{ $t(distanceKey('odometer_all_entries', unit)) }}</label>
      </div>
      <div class="odo-actions">
        <button v-if="data.suggested_odometer_start != null && data.odometer_start == null" type="button" class="ov-btn" @click="start = data.suggested_odometer_start">{{ $t('timeOverview.odometer_use_prev', { km: fmtKm(data.suggested_odometer_start), unit }) }}</button>
        <button type="submit" class="ov-btn ov-btn-primary" :disabled="saving">{{ $t('common.save') }}</button>
      </div>
    </form>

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

    <div class="ov-table-wrap">
      <table class="ov-table">
        <caption>{{ $t('timeOverview.travel_by_month') }}</caption>
        <thead><tr>
          <th scope="col">{{ $t('timeOverview.month') }}</th>
          <th v-for="c in cols" :key="c.key" scope="col">{{ c.label }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="m in data.months" :key="m.month">
            <th scope="row" class="ov-left">{{ monthName(locale, m.month) }}</th>
            <td v-for="c in cols" :key="c.key">{{ c.fmt(m[c.key]) }}</td>
          </tr>
        </tbody>
        <tfoot><tr>
          <th scope="row" class="ov-left">{{ $t('timeOverview.total') }}</th>
          <td v-for="c in cols" :key="c.key">{{ c.fmt(c.key === 'days' ? data.total_days : data.total[c.key]) }}</td>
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
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { fmtHM, fmtKm, monthName, distanceKey } from '@/utils/timeOverviewFormat'
import './overview.css'

const props = defineProps({
  data: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  // Distance unit label ('km' | 'mi'); distances are stored as entered.
  unit: { type: String, default: 'km' },
})
// 'save-odometer' carries { odometer_start, odometer_end } (number or null to clear).
const emit = defineEmits(['save-odometer'])
const { t, locale } = useI18n()

const start = ref(props.data.odometer_start ?? '')
const end = ref(props.data.odometer_end ?? '')
const allEntries = ref(!!props.data.business_km_all_entries)
watch(() => [props.data.odometer_start, props.data.odometer_end, props.data.business_km_all_entries], ([a, b, c]) => { start.value = a ?? ''; end.value = b ?? ''; allEntries.value = !!c })

function toNum(v) {
  const raw = String(v ?? '').trim().replace(',', '.')
  const n = parseFloat(raw)
  return raw === '' || !Number.isFinite(n) ? null : n
}
function save() {
  emit('save-odometer', { odometer_start: toNum(start.value), odometer_end: toNum(end.value), business_km_all_entries: allEntries.value })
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
.odo-form { max-width: 460px; }
.odo-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
</style>
