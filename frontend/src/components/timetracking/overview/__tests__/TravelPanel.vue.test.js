import { describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/en.json'
import TravelPanel from '../TravelPanel.vue'

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } })
const acc = (o = {}) => ({ entries: 0, days: 0, total_minutes: 0, own_minutes: 0, declarable_minutes: 0, distance: 0, ...o })

const march = [
  { date: '2026-03-02', ...acc({ distance: 12.5 }), customers: ['Acme'], routes: [] },
  { date: '2026-03-30', ...acc({ entries: 2, days: 1, total_minutes: 195, own_minutes: 150, declarable_minutes: 45, distance: 190 }),
    customers: ['Acme'], routes: [{ route: 'Python - Plaats', direction: 'out' }, { route: 'Python - Plaats', direction: 'back' }] },
]
const data = (perDay = true) => ({
  year: 2026,
  months: Array.from({ length: 12 }, (_, i) => ({
    month: i + 1,
    ...(i === 2 ? acc({ entries: 2, days: 1, total_minutes: 195, own_minutes: 150, declarable_minutes: 45, distance: 202.5 }) : acc()),
    ...(perDay ? { per_day: i === 2 ? march : [] } : {}),
  })),
  total: acc(), out: acc(), back: acc(), no_direction: acc(), by_customer: [], by_route: [],
  entries_without_distance: 0, total_days: 1, travel_project_count: 1,
  odometer_start: null, odometer_end: null, total_km: null, business_km: 0, private_km: null,
})

beforeEach(() => setActivePinia(createPinia()))

describe('TravelPanel month per day', () => {
  const mountIt = (d) => mount(TravelPanel, { props: { data: d }, global: { plugins: [i18n] }, attachTo: document.body })

  it('opens a month with its travel days, routes and customers', async () => {
    const w = mountIt(data())
    const btn = w.findAll('.ov-month-link')[2]
    expect(btn.attributes('aria-label')).toBe('Show March per day')
    await btn.trigger('click')

    expect(w.get('.ov-month-title').text()).toBe('March 2026')
    expect(document.activeElement).toBe(w.get('.ov-month-title').element)
    const rows = w.findAll('.ov-month tbody tr')
    expect(rows).toHaveLength(2)
    // kilometres of a work entry only: no entries, no route
    expect(rows[0].findAll('td')[0].text()).toBe('')
    expect(rows[0].findAll('td')[2].text()).toBe('')
    const cells = rows[1].findAll('td')
    expect(cells[0].text()).toBe('Python - Plaats (Outbound, Return)')
    expect(cells[1].text()).toBe('Acme')
    expect(cells[3].text()).toBe('3:15')
    expect(w.get('.ov-month tfoot').text()).toContain('3:15')
    w.unmount()
  })

  it('says so for a month without travel, and returns to the year', async () => {
    const w = mountIt(data())
    await w.findAll('.ov-month-link')[2].trigger('click')
    await w.get('[aria-label="Next month"]').trigger('click')
    expect(w.get('.ov-month tbody').text()).toBe('No travel or distance booked in April.')
    await w.findAll('.ov-month-nav button')[0].trigger('click')
    await flushPromises()
    expect(w.find('.ov-month').exists()).toBe(false)
    expect(document.activeElement).toBe(w.findAll('.ov-month-link')[3].element)
    w.unmount()
  })

  it('shows booked, net booked and net difference from a newer server', async () => {
    const net = (n, b, nb) => ({ norm_minutes: n, booked_minutes: b, net_booked_minutes: nb, net_diff_minutes: nb - n })
    const d = data()
    d.net = net(115200, 113000, 112000)
    d.months = d.months.map((m) => ({ ...m, ...net(9600, 9000, 8500) }))
    d.months[2].per_day = march.map((x, i) => ({ ...x, ...net(480, 600, i ? 525 : 480) }))
    const w = mountIt(d)
    const card = w.findAll('.ov-card').find((c) => c.get('dt').text() === 'Net difference')
    expect(card.get('dd').text()).toBe('-53:20')
    expect(card.get('dd').classes()).toContain('diff-neg')
    const month = w.findAll('.ov-month-link')[0].element.closest('tr')
    expect(month.textContent).toContain('141:40') // 8500 min net booked
    expect(month.textContent).toContain('-18:20')

    await w.findAll('.ov-month-link')[2].trigger('click')
    const rows = w.findAll('.ov-month tbody tr')
    expect(rows[1].findAll('td').at(-1).text()).toBe('+0:45')
    // totals add up the days shown
    expect(w.get('.ov-month tfoot').findAll('td').at(-2).text()).toBe('16:45')
    expect(w.get('.ov-month tfoot').findAll('td').at(-1).text()).toBe('+0:45')
    w.unmount()
  })

  it('leaves the net columns out for an older server', () => {
    const w = mountIt(data())
    expect(w.text()).not.toContain('Net difference')
    w.unmount()
  })

  it('keeps months as plain text when the server sends no days', () => {
    const w = mountIt(data(false))
    expect(w.find('.ov-month-link').exists()).toBe(false)
    w.unmount()
  })
})

describe('TravelPanel car changes', () => {
  const change = { date: '2026-05-01', old_end: 12000, new_start: 50 }
  const mountIt = (changes) => mount(TravelPanel, {
    props: { data: { ...data(), odometer_start: 10000, odometer_end: 900, odometer_changes: changes } },
    global: { plugins: [i18n] },
  })

  it('saves the changes with the year readings', async () => {
    const w = mountIt([change])
    await w.get('.odo-form').trigger('submit')
    expect(w.emitted('save-odometer')[0][0].odometer_changes).toEqual([change])
  })

  it('refuses a change without a date or with a lower end reading', async () => {
    for (const bad of [{ ...change, date: '' }, { ...change, old_end: 9000 }]) {
      const w = mountIt([bad])
      await w.get('.odo-form').trigger('submit')
      expect(w.emitted('save-odometer')).toBeUndefined()
      expect(w.find('[role="alert"]').exists()).toBe(true)
    }
  })
})
