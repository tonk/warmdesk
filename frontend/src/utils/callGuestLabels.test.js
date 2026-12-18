import { describe, it, expect } from 'vitest'
import { decorateGuestNames, isGuestIdentity } from './callGuestLabels'

describe('decorateGuestNames', () => {
  it('leaves members alone and badges a single guest', () => {
    const items = [
      { identity: '1', name: 'alice' },
      { identity: 'guest-aa', name: 'Gwen' },
    ]
    decorateGuestNames(items, 'Guest')
    expect(items.map((i) => i.name)).toEqual(['alice', 'Gwen · Guest'])
  })

  it('numbers guests with the same name in join order, case-insensitively', () => {
    const items = [
      { identity: 'guest-b', name: 'gwen', joinedAt: 200 },
      { identity: 'guest-a', name: 'Gwen', joinedAt: 100 },
      { identity: 'guest-c', name: 'Bert', joinedAt: 50 },
    ]
    decorateGuestNames(items, 'Guest')
    expect(items.map((i) => i.name)).toEqual(['gwen (2) · Guest', 'Gwen (1) · Guest', 'Bert · Guest'])
  })

  it('numbers all tiles of one guest the same (camera + screen share)', () => {
    const items = [
      { identity: 'guest-a', name: 'Gwen', joinedAt: 1 },
      { identity: 'guest-a', name: 'Gwen', joinedAt: 1 },
      { identity: 'guest-b', name: 'Gwen', joinedAt: 2 },
    ]
    decorateGuestNames(items, 'Guest')
    expect(items.map((i) => i.name)).toEqual(['Gwen (1) · Guest', 'Gwen (1) · Guest', 'Gwen (2) · Guest'])
  })

  it('a guest posing as a member is still badged', () => {
    const items = [{ identity: '1', name: 'alice' }, { identity: 'guest-x', name: 'alice' }]
    decorateGuestNames(items, 'Guest')
    expect(items.map((i) => i.name)).toEqual(['alice', 'alice · Guest'])
  })

  it('falls back to the badge for an empty name', () => {
    const items = [{ identity: 'guest-x', name: '' }]
    decorateGuestNames(items, 'Guest')
    expect(items[0].name).toBe('Guest · Guest')
  })

  it('isGuestIdentity', () => {
    expect(isGuestIdentity('guest-1')).toBe(true)
    expect(isGuestIdentity(7)).toBe(false)
  })
})
