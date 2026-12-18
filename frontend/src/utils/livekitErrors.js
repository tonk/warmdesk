/**
 * Turn a livekit-client connect error into one of our error codes, so the user
 * is told *why* a call failed instead of a generic "could not connect".
 *
 * Codes (all have a `call.*` string): livekit_token_rejected, livekit_unreachable,
 * livekit_media_failed, livekit_connect_failed (anything else).
 *
 * @param {unknown} err the error thrown by room.connect()
 * @param {Record<string, number>} [Reason] livekit-client's ConnectionErrorReason enum
 */
export function classifyLiveKitError(err, Reason = {}) {
  const reason = err?.reason
  const status = err?.status ?? err?.context?.status
  const msg = String(err?.message || '')
  if (reason === Reason.NotAllowed || status === 401 || status === 403) return 'livekit_token_rejected'
  if (
    reason === Reason.ServerUnreachable ||
    reason === Reason.WebSocket ||
    reason === Reason.ServiceNotFound ||
    reason === Reason.Timeout ||
    /signal connection|websocket/i.test(msg)
  ) {
    return 'livekit_unreachable'
  }
  if (/could not establish .*connection|peer ?connection|transport|\bice\b/i.test(msg)) return 'livekit_media_failed'
  return 'livekit_connect_failed'
}

/** True when this runtime has no WebRTC at all (e.g. a WebKitGTK without webrtcbin). */
export function webRtcMissing() {
  return typeof RTCPeerConnection === 'undefined'
}

/** Host part of a LiveKit URL for error messages; '' when it can't be parsed. */
export function liveKitHost(url) {
  try {
    return new URL(url).host
  } catch {
    return ''
  }
}
