import { describe, it, expect } from 'vitest'
import { classifyLiveKitError, liveKitHost } from './livekitErrors'

const Reason = { NotAllowed: 0, ServerUnreachable: 1, InternalError: 2, Cancelled: 3, LeaveRequest: 4, Timeout: 5, WebSocket: 6, ServiceNotFound: 7 }

describe('classifyLiveKitError', () => {
  it('token rejected', () => {
    expect(classifyLiveKitError({ reason: 0, status: 401 }, Reason)).toBe('livekit_token_rejected')
    expect(classifyLiveKitError({ reason: 2, context: { status: 403 } }, Reason)).toBe('livekit_token_rejected')
  })
  it('server unreachable (also what a bad TLS certificate looks like)', () => {
    expect(classifyLiveKitError({ reason: 1, message: 'could not establish signal connection' }, Reason)).toBe('livekit_unreachable')
    expect(classifyLiveKitError({ message: 'WebSocket closed' }, Reason)).toBe('livekit_unreachable')
    expect(classifyLiveKitError({ reason: 5 }, Reason)).toBe('livekit_unreachable')
  })
  it('media connection failed', () => {
    expect(classifyLiveKitError({ reason: 2, message: 'could not establish pc connection' }, Reason)).toBe('livekit_media_failed')
    expect(classifyLiveKitError({ reason: 2, message: 'could not establish publisher connection, state: failed' }, Reason)).toBe('livekit_media_failed')
  })
  it('falls back to the generic code', () => {
    expect(classifyLiveKitError(new Error('boom'), Reason)).toBe('livekit_connect_failed')
    expect(classifyLiveKitError(undefined, Reason)).toBe('livekit_connect_failed')
  })
})

describe('liveKitHost', () => {
  it('extracts the host', () => {
    expect(liveKitHost('wss://livekit.example.nl')).toBe('livekit.example.nl')
    expect(liveKitHost('ws://127.0.0.1:7880')).toBe('127.0.0.1:7880')
    expect(liveKitHost('nonsense')).toBe('')
  })
})
