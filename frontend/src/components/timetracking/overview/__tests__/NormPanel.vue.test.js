import { describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/en.json'
import NormPanel from '../NormPanel.vue'
import { fmtKm } from '@/utils/timeOverviewFormat'

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } })

const row = (month, o = {}) => ({
  month, norm_days: 20, norm_minutes: 9600, worked_minutes: 9000, travel_minutes: 600,
  travel_declarable_minutes: 300, distance: 85.5,
  sick_minutes: 0, vacation_minutes: 480, booked_minutes: 9480, diff_minutes: -120,
  booked_days: 19, unbooked_norm_days: 1, past_unbooked_norm_days: 1, ...o,
})

const fixture = {
  year: 2026, hours_per_week: 40, norm_minutes_per_day: 480, weekdays: 261,
  holiday_weekdays: ['2026-12-25', '2026-12-28'],
  holiday_names: { '2026-12-25': 'Eerste Kerstdag' },
  months: Array.from({ length: 12 }, (_, i) => row(i + 1, i === 0 ? { diff_minutes: 90, booked_minutes: 9690 } : {})),
  total: row(0, { norm_days: 240, norm_minutes: 115200, booked_minutes: 113760, diff_minutes: -1440, booked_days: 200, unbooked_norm_days: 12, past_unbooked_norm_days: 3 }),
  norm_to_date_minutes: 60000, booked_to_date_minutes: 59000, diff_to_date_minutes: -1000, planned_minutes: 480,
  total_days: 198,
}

beforeEach(() => setActivePinia(createPinia()))

describe('NormPanel', () => {
  const mountIt = () => mount(NormPanel, { props: { data: fixture }, global: { plugins: [i18n] } })

  it('renders a row per month plus a totals row', () => {
    const w = mountIt()
    expect(w.findAll('tbody tr')).toHaveLength(12)
    expect(w.get('tbody tr').text()).toContain('January')
    expect(w.get('tfoot').text()).toContain('1896:00') // 113760 min
  })

  it('shows signed, coloured differences', () => {
    const w = mountIt()
    const first = w.get('tbody tr').findAll('td')[10]
    expect(first.text()).toBe('+1:30')
    expect(first.classes()).toContain('diff-pos')
    const second = w.findAll('tbody tr')[1].findAll('td')[10]
    expect(second.text()).toBe('-2:00')
    expect(second.classes()).toContain('diff-neg')
  })

  it('uses the API unique day total, not a sum of rows', () => {
    const w = mountIt()
    const cells = w.get('tfoot').findAll('td')
    expect(cells[12].text()).toBe('198')
    expect(w.text()).toContain('198')
  })

  it('shows the number of vacation days in the norm line', () => {
    // total vacation 480 min at 480 min a day = 1 day
    expect(mountIt().text()).toContain('Norm based on 40 hours per week (8:00 per day). Vacation days booked: 1.')
  })

  it('counts part days when the norm day is shorter', () => {
    const data = { ...fixture, hours_per_week: 36, norm_minutes_per_day: 432, total: { ...fixture.total, vacation_minutes: 648 } }
    const w = mount(NormPanel, { props: { data }, global: { plugins: [i18n] } })
    expect(w.text()).toContain('Vacation days booked: 1.5.')
  })

  it('shows the declarable travel time and the kilometres', () => {
    const cells = mountIt().get('tbody tr').findAll('td')
    expect(cells[3].text()).toBe('10:00')
    expect(cells[4].text()).toBe('5:00')
    expect(cells[5].text()).toBe(fmtKm(85.5))
  })

  it('shows booked minus the non-declarable travel time as a column and a card', () => {
    const w = mountIt()
    // 9690 booked - (600 travel - 300 declarable) = 9390 min
    expect(w.get('tbody tr').findAll('td')[9].text()).toBe('156:30')
    expect(w.get('thead').text()).toContain('Net booked')
    const card = w.findAll('.ov-card').find((c) => c.get('dt').text() === 'Net booked')
    expect(card.get('dd').text()).toBe('1891:00') // 113760 - 300
    expect(w.text()).toContain('Net booked = booked hours minus the non-declarable travel time')
  })

  it('shows the net difference (net booked minus the norm) as a column and a card', () => {
    const w = mountIt()
    // January: 9690 booked - 300 own travel = 9390 net, norm 9600 -> -3:30
    const cell = w.get('tbody tr').findAll('td')[11]
    expect(cell.text()).toBe('-3:30')
    expect(cell.classes()).toContain('diff-neg')
    const card = w.findAll('.ov-card').find((c) => c.get('dt').text() === 'Net difference')
    expect(card.get('dd').text()).toBe('-29:00') // 113460 net - 115200 norm
  })

  it('uses the server value for net booked when it is sent', () => {
    const data = { ...fixture, total: { ...fixture.total, net_booked_minutes: 60 } }
    const w = mount(NormPanel, { props: { data }, global: { plugins: [i18n] } })
    expect(w.findAll('.ov-card').find((c) => c.get('dt').text() === 'Net booked').get('dd').text()).toBe('1:00')
  })

  it('lists the holiday weekdays', () => {
    expect(mountIt().text()).toContain('2026-12-25')
  })

  it('describes each holiday with its weekday and name in a tooltip', () => {
    const items = mountIt().findAll('.ov-holiday')
    const tip = items[0].get('[role="tooltip"]')
    expect(tip.text()).toBe('Friday · Eerste Kerstdag')
    expect(items[0].attributes('tabindex')).toBe('0')
    expect(items[0].attributes('aria-describedby')).toBe(tip.attributes('id'))
    // no description: only the weekday
    expect(items[1].get('[role="tooltip"]').text()).toBe('Monday')
  })

  describe('month per day', () => {
    // March 2026 with two days: a Saturday with work and a Monday norm day.
    const days = [
      { date: '2026-03-28', weekend: true, holiday: false, norm_day: false, planned: false, entries: 1,
        norm_minutes: 0, worked_minutes: 60, travel_minutes: 0, travel_declarable_minutes: 0, distance: 0,
        sick_minutes: 0, vacation_minutes: 0, booked_minutes: 60, diff_minutes: 60 },
      { date: '2026-03-30', weekend: false, holiday: false, norm_day: true, planned: false, entries: 2,
        norm_minutes: 480, worked_minutes: 585, travel_minutes: 105, travel_declarable_minutes: 30, distance: 52.5,
        sick_minutes: 0, vacation_minutes: 0, booked_minutes: 585, diff_minutes: 105 },
      { date: '2026-03-31', weekend: false, holiday: true, norm_day: false, planned: false, entries: 0,
        norm_minutes: 0, worked_minutes: 0, travel_minutes: 0, travel_declarable_minutes: 0, distance: 0,
        sick_minutes: 0, vacation_minutes: 0, booked_minutes: 0, diff_minutes: 0 },
    ]
    const withDays = {
      ...fixture,
      holiday_names: { ...fixture.holiday_names, '2026-03-31': 'Testdag' },
      months: fixture.months.map((m) => ({ ...m, days: m.month === 3 ? days : [] })),
    }
    const mountDays = () => mount(NormPanel, { props: { data: withDays }, global: { plugins: [i18n] }, attachTo: document.body })

    it('makes each month a button that opens its days', async () => {
      const w = mountDays()
      const btn = w.findAll('.ov-month-link')[2]
      expect(btn.text()).toBe('March')
      expect(btn.attributes('aria-label')).toBe('Show March per day')
      await btn.trigger('click')

      expect(w.get('.ov-month-title').text()).toBe('March 2026')
      expect(document.activeElement).toBe(w.get('.ov-month-title').element)
      const rows = w.findAll('.ov-month tbody tr')
      expect(rows).toHaveLength(3)
      expect(rows[0].text()).toContain('Weekend')
      expect(rows[0].findAll('td')[9].text()).toBe('+1:00')
      const mon = rows[1].findAll('td')
      expect(mon[0].text()).toBe('8:00')
      expect(mon[2].text()).toBe('1:45')
      expect(mon[8].text()).toBe('8:30') // net: 9:45 minus 1:15 own travel time
      expect(mon[9].text()).toBe('+1:45')
      expect(mon[9].classes()).toContain('diff-pos')
      // a holiday without bookings: its name, no difference
      expect(rows[2].text()).toContain('Testdag')
      expect(rows[2].findAll('td')[9].text()).toBe('')
      w.unmount()
    })

    it('steps between months and returns to the year with focus on the month', async () => {
      const w = mountDays()
      await w.findAll('.ov-month-link')[2].trigger('click')
      await w.get('[aria-label="Next month"]').trigger('click')
      expect(w.get('.ov-month-title').text()).toBe('April 2026')
      await w.findAll('.ov-month-nav button')[0].trigger('click')
      await flushPromises()
      expect(w.find('.ov-month').exists()).toBe(false)
      expect(document.activeElement).toBe(w.findAll('.ov-month-link')[3].element)
      w.unmount()
    })

    it('keeps months as plain text when the server sends no days', () => {
      expect(mountIt().find('.ov-month-link').exists()).toBe(false)
    })
  })
})
