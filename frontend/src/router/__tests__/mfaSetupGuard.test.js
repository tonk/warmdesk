import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

// Views are not under test: replace every lazy route component with a stub.
vi.mock('@/router/lazyWithReload', () => ({ lazyWithReload: () => ({ render: () => null }) }))
vi.mock('@/api/client', () => ({ default: { get: vi.fn(), post: vi.fn(), defaults: { headers: { common: {} } } } }))

import router from '@/router'
import { useAuthStore } from '@/stores/auth'

describe('router: required MFA not set up', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    await router.push('/login')
  })

  it('sends every page to Settings while MFA setup is required', async () => {
    const auth = useAuthStore()
    auth.user = { id: 1, global_role: 'user', mfa_setup_required: true }
    await router.push('/projects')
    expect(router.currentRoute.value.name).toBe('settings')
    expect(router.currentRoute.value.query.mfasetup).toBe('1')

    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('settings')
  })

  it('lets the user through once MFA is set up', async () => {
    const auth = useAuthStore()
    auth.user = { id: 1, global_role: 'user' }
    expect(auth.mfaSetupRequired).toBe(false)
    await router.push('/settings?tab=x')
    await router.push('/')
    expect(router.currentRoute.value.path).toBe('/')
  })
})
