/**
 * Labels for call tiles so guests can always be told apart from members and
 * from each other: every guest gets a "Guest" badge (so nobody can pass as a
 * member by typing a member's name) and guests that chose the same name are
 * numbered in join order.
 */

export const isGuestIdentity = (identity) => String(identity).startsWith('guest-')

/**
 * @param {{identity: string|number, name: string, joinedAt?: number}[]} items
 *   tiles/participants; each item's `name` is replaced in place for guests.
 * @param {string} badge translated "Guest"
 */
export function decorateGuestNames(items, badge) {
  const byName = new Map() // name → Map(identity → joinedAt)
  for (const it of items) {
    if (!isGuestIdentity(it.identity)) continue
    const key = (it.name || '').trim().toLowerCase()
    if (!byName.has(key)) byName.set(key, new Map())
    byName.get(key).set(String(it.identity), it.joinedAt || 0)
  }
  const rank = new Map() // identity → 1-based number among same-named guests (only when >1)
  for (const ids of byName.values()) {
    if (ids.size < 2) continue
    const order = [...ids.entries()].sort((a, b) => a[1] - b[1] || a[0].localeCompare(b[0]))
    order.forEach(([id], i) => rank.set(id, i + 1))
  }
  for (const it of items) {
    if (!isGuestIdentity(it.identity)) continue
    const base = (it.name || '').trim() || badge
    const n = rank.get(String(it.identity))
    it.name = `${base}${n ? ` (${n})` : ''} · ${badge}`
  }
}
