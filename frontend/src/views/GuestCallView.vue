<template>
  <div v-if="phase !== 'active'" class="auth-page">
    <div class="auth-card">
      <div class="auth-logo">
        <img :src="systemStore.logoSrc" alt="WarmDesk" style="height:36px;width:auto" />
      </div>
      <h1 class="auth-title">{{ $t('guestCall.title') }}</h1>

      <p v-if="phase === 'loading'" class="auth-hint" role="status">{{ $t('common.loading') }}</p>

      <p v-else-if="phase === 'invalid'" class="auth-error" role="alert">{{ $t('guestCall.invalid') }}</p>

      <template v-else>
        <p class="auth-hint">
          {{ info.conversation_name
            ? $t('guestCall.joining', { name: info.conversation_name })
            : $t('guestCall.intro') }}
        </p>
        <p v-if="phase === 'left'" class="auth-hint" role="status">{{ $t('guestCall.left') }}</p>
        <form @submit.prevent="join">
          <div class="form-group">
            <label class="form-label" for="guest-name">{{ $t('guestCall.name_label') }}</label>
            <input
              id="guest-name"
              class="form-input"
              type="text"
              v-model="name"
              maxlength="40"
              autocomplete="name"
              required
              autofocus
            />
          </div>
          <p v-if="error" class="auth-error" role="alert">{{ error }}</p>
          <button type="submit" class="btn btn-primary" style="width:100%" :disabled="busy || !name.trim()">
            <span v-if="busy" class="spinner" style="width:16px;height:16px;border-width:2px"></span>
            {{ phase === 'left' ? $t('guestCall.rejoin') : $t('guestCall.join') }}
          </button>
        </form>
      </template>
    </div>
  </div>

  <main v-else class="guest-call" :aria-label="$t('guestCall.title')">
    <div class="guest-main">
    <div class="guest-grid">
      <LkVideoCell
        v-for="tile in tiles"
        :key="tile.sid"
        :track="tile.videoTrack"
        :label="tile.name"
        :is-local="tile.isLocal"
        :camera-off="tile.cameraOff"
        :is-screen-share="tile.isScreenShare"
      />
    </div>
    <aside v-if="allowChat && chatOpen" class="guest-chat" :aria-label="$t('guestCall.chat')">
      <div class="guest-chat-msgs" ref="msgsEl" role="log" aria-live="polite">
        <div v-for="m in chat" :key="m.id" :class="['guest-chat-row', { own: m.own }]">
          <span class="guest-chat-name">{{ m.own ? $t('guestCall.you') : m.name }}</span>
          <div class="guest-chat-body">{{ m.body }}</div>
        </div>
      </div>
      <form class="guest-chat-compose" @submit.prevent="sendChat">
        <label class="sr-only" for="guest-chat-input">{{ $t('guestCall.chat_message') }}</label>
        <input id="guest-chat-input" v-model="draft" class="form-input" type="text" maxlength="2000" autocomplete="off" :placeholder="$t('guestCall.chat_message')" />
        <button type="submit" class="btn btn-primary btn-sm" :disabled="!draft.trim()">{{ $t('guestCall.send') }}</button>
      </form>
    </aside>
    </div>
    <div class="guest-controls" role="toolbar" :aria-label="$t('guestCall.title')">
      <button :class="['vc-btn', { active: muted }]" :aria-label="muted ? $t('call.unmute') : $t('call.mute')" :aria-pressed="muted" @click="toggleMute">
        <svg v-if="!muted" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 1a3 3 0 0 0-3 3v8a3 3 0 0 0 6 0V4a3 3 0 0 0-3-3z"/>
          <path d="M19 10v2a7 7 0 0 1-14 0v-2"/>
          <line x1="12" y1="19" x2="12" y2="23"/><line x1="8" y1="23" x2="16" y2="23"/>
        </svg>
        <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <line x1="1" y1="1" x2="23" y2="23"/>
          <path d="M9 9v3a3 3 0 0 0 5.12 2.12M15 9.34V4a3 3 0 0 0-5.94-.6"/>
          <path d="M17 16.95A7 7 0 0 1 5 12v-2m14 0v2a7 7 0 0 1-.11 1.23"/>
          <line x1="12" y1="19" x2="12" y2="23"/><line x1="8" y1="23" x2="16" y2="23"/>
        </svg>
      </button>
      <button :class="['vc-btn', { active: cameraOff }]" :aria-label="cameraOff ? $t('call.camera_on') : $t('call.camera_off')" :aria-pressed="cameraOff" @click="toggleCamera">
        <svg v-if="!cameraOff" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <polygon points="23 7 16 12 23 17 23 7"/>
          <rect x="1" y="5" width="15" height="14" rx="2" ry="2"/>
        </svg>
        <svg v-else width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <line x1="1" y1="1" x2="23" y2="23"/>
          <path d="M21 21H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h3m3-3h6l2 3h4a2 2 0 0 1 2 2v9.34"/>
        </svg>
      </button>
      <button v-if="allowChat" :class="['vc-btn', { active: chatOpen }]" :aria-label="$t('guestCall.chat')" :aria-pressed="chatOpen" @click="chatOpen = !chatOpen">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>
        </svg>
      </button>
      <button class="vc-btn end-btn" :aria-label="$t('call.hangup')" @click="leave">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M10.68 13.31a16 16 0 0 0 3.41 2.6l1.27-1.27a2 2 0 0 1 2.11-.45 12.84 12.84 0 0 0 2.81.7 2 2 0 0 1 1.72 2v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.42 19.42 0 0 1-3.33-2.67m-2.67-3.34a19.79 19.79 0 0 1-3.07-8.63A2 2 0 0 1 3.6 1.27h3a2 2 0 0 1 2 1.72 12.84 12.84 0 0 0 .7 2.81 2 2 0 0 1-.45 2.11L7.91 9.91M1 1l22 22"/>
        </svg>
      </button>
    </div>
  </main>
</template>

<script setup>
import { ref, reactive, nextTick, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { guestCallApi } from '@/api/messages'
import { useSystemStore } from '@/stores/system'
import { decorateGuestNames } from '@/utils/callGuestLabels'
import LkVideoCell from '@/components/call/LkVideoCell.vue'

const { t } = useI18n()
const route = useRoute()
const systemStore = useSystemStore()
const token = String(route.params.token || '')

const phase = ref('loading') // loading | invalid | ready | active | left
const info = reactive({ conversation_name: '' })
const name = ref('')
const busy = ref(false)
const error = ref('')
const muted = ref(false)
const cameraOff = ref(true)
const tiles = reactive([])
const allowChat = ref(false)
const chatOpen = ref(true)
const chat = reactive([])
const draft = ref('')
const msgsEl = ref(null)
let chatSeq = 0
const CHAT_TOPIC = 'guest-chat'
const MEMBER_TOPIC = 'member-chat'
const enc = new TextEncoder()
const dec = new TextDecoder()

let lk = null
let room = null
const audioEls = new Map() // track sid → <audio>

onMounted(async () => {
  try {
    const res = await guestCallApi.info(token)
    info.conversation_name = res.data?.conversation_name || ''
    allowChat.value = !!res.data?.allow_chat
    phase.value = 'ready'
  } catch {
    phase.value = 'invalid'
  }
})

onUnmounted(() => { void disconnect() })

function syncTiles() {
  tiles.splice(0, tiles.length)
  if (!room || !lk) return
  const { Track } = lk
  const push = (p, isLocal) => {
    const cam = p.getTrackPublication(Track.Source.Camera)
    tiles.push({
      sid: `${isLocal ? 'local' : p.sid}-cam`,
      identity: p.identity,
      joinedAt: p.joinedAt ? p.joinedAt.getTime() : 0,
      name: p.name || '',
      videoTrack: cam?.videoTrack ?? null,
      cameraOff: cam ? cam.isMuted : true,
      isLocal,
      isScreenShare: false,
    })
    const scr = p.getTrackPublication(Track.Source.ScreenShare)?.videoTrack
    if (scr) {
      tiles.push({ sid: `${isLocal ? 'local' : p.sid}-scr`, identity: p.identity, joinedAt: p.joinedAt ? p.joinedAt.getTime() : 0, name: p.name || '', videoTrack: scr, cameraOff: false, isLocal, isScreenShare: true })
    }
  }
  push(room.localParticipant, true)
  const remotes = [...room.remoteParticipants.values()].sort((a, b) => String(a.identity).localeCompare(String(b.identity)))
  for (const p of remotes) push(p, false)
  decorateGuestNames(tiles, t('call.guest_badge'))
  const cam = room.localParticipant.getTrackPublication(Track.Source.Camera)
  cameraOff.value = cam ? cam.isMuted : true
  const mic = room.localParticipant.getTrackPublication(Track.Source.Microphone)
  muted.value = mic ? mic.isMuted : false
}

function attachAudio(track) {
  if (track.kind !== 'audio') return
  const el = track.attach()
  el.style.display = 'none'
  document.body.appendChild(el)
  audioEls.set(track.sid, el)
}

function detachAudio(track) {
  if (track.kind !== 'audio') return
  track.detach().forEach((el) => el.remove())
  audioEls.delete(track.sid)
}

async function join() {
  const displayName = name.value.trim()
  if (!displayName || busy.value) return
  busy.value = true
  error.value = ''
  try {
    let creds
    try {
      creds = (await guestCallApi.join(token, displayName)).data
    } catch (e) {
      const status = e?.response?.status
      if (status === 404) { phase.value = 'invalid'; return }
      error.value = status === 503 ? t('guestCall.unavailable') : t('guestCall.connect_failed')
      return
    }
    lk = lk || (await import('livekit-client'))
    allowChat.value = !!creds.allow_chat
    chat.splice(0, chat.length)
    const { Room, RoomEvent } = lk
    room = new Room({ adaptiveStream: true, dynacast: true })
    room
      .on(RoomEvent.ParticipantConnected, syncTiles)
      .on(RoomEvent.ParticipantDisconnected, syncTiles)
      .on(RoomEvent.TrackSubscribed, (track) => { attachAudio(track); syncTiles() })
      .on(RoomEvent.TrackUnsubscribed, (track) => { detachAudio(track); syncTiles() })
      .on(RoomEvent.LocalTrackPublished, syncTiles)
      .on(RoomEvent.LocalTrackUnpublished, syncTiles)
      .on(RoomEvent.TrackMuted, syncTiles)
      .on(RoomEvent.TrackUnmuted, syncTiles)
      .on(RoomEvent.DataReceived, onData)
      .on(RoomEvent.Disconnected, () => { void leave() })
    try {
      await room.connect(creds.url, creds.token)
      try { await room.startAudio() } catch { /* needs a gesture; join click counts */ }
      await room.localParticipant.setMicrophoneEnabled(true)
      try { await room.localParticipant.setCameraEnabled(true) } catch { /* audio only */ }
    } catch {
      await disconnect()
      error.value = t('guestCall.connect_failed')
      return
    }
    phase.value = 'active'
    syncTiles()
  } finally {
    busy.value = false
  }
}

function pushChat(m) {
  chat.push({ id: `c${++chatSeq}`, ...m })
  if (chat.length > 200) chat.splice(0, chat.length - 200)
  nextTick(() => { if (msgsEl.value) msgsEl.value.scrollTop = msgsEl.value.scrollHeight })
}

// Sender identity is set by LiveKit, so a guest can't pose as a member: the
// member topic is only trusted from non-guest identities.
function onData(payload, participant, _kind, topic) {
  if (!allowChat.value || !participant) return
  const fromGuest = String(participant.identity).startsWith('guest-')
  let msg
  try { msg = JSON.parse(dec.decode(payload)) } catch { return }
  const body = String(msg?.body || '').trim().slice(0, 2000)
  if (!body) return
  if (topic === MEMBER_TOPIC && !fromGuest) {
    pushChat({ name: String(msg.from || '').slice(0, 80) || 'WarmDesk', body, own: false })
  } else if (topic === CHAT_TOPIC && fromGuest) {
    pushChat({
      name: tiles.find((x) => x.identity === participant.identity)?.name
        || `${participant.name || ''} · ${t('call.guest_badge')}`.trim(),
      body,
      own: false,
    })
  }
}

async function sendChat() {
  const body = draft.value.trim()
  if (!body || !room || !allowChat.value) return
  try {
    await room.localParticipant.publishData(enc.encode(JSON.stringify({ body })), { reliable: true, topic: CHAT_TOPIC })
    pushChat({ name: '', body, own: true })
    draft.value = ''
  } catch { /* permission revoked or disconnected */ }
}

async function toggleMute() {
  if (!room) return
  await room.localParticipant.setMicrophoneEnabled(muted.value)
  syncTiles()
}

async function toggleCamera() {
  if (!room) return
  try { await room.localParticipant.setCameraEnabled(cameraOff.value) } catch { /* no camera */ }
  syncTiles()
}

async function disconnect() {
  const r = room
  room = null
  tiles.splice(0, tiles.length)
  audioEls.forEach((el) => el.remove())
  audioEls.clear()
  if (!r) return
  try { r.removeAllListeners(); await r.disconnect() } catch { /* already gone */ }
}

async function leave() {
  if (!room) return
  await disconnect()
  phase.value = 'left'
}
</script>

<style scoped>
.guest-call {
  position: fixed;
  inset: 0;
  display: flex;
  flex-direction: column;
  background: #111;
}
.guest-main { flex: 1; display: flex; min-height: 0; }
.guest-chat {
  width: 300px; display: flex; flex-direction: column; background: var(--color-surface, #fff);
  color: var(--color-text, #111); border-left: 1px solid var(--color-border, #ddd);
}
.guest-chat-msgs { flex: 1; overflow-y: auto; padding: 10px; display: flex; flex-direction: column; gap: 8px; }
.guest-chat-row.own { align-items: flex-end; text-align: right; }
.guest-chat-name { font-size: 11px; opacity: 0.7; }
.guest-chat-body { white-space: pre-wrap; word-break: break-word; }
.guest-chat-compose { display: flex; gap: 6px; padding: 8px; border-top: 1px solid var(--color-border, #ddd); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.guest-grid {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 8px;
  padding: 8px;
  align-content: center;
  overflow: auto;
}
.guest-controls {
  display: flex;
  justify-content: center;
  gap: 12px;
  padding: 12px;
  background: rgba(0, 0, 0, 0.6);
}
.vc-btn {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  border: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: rgba(255, 255, 255, 0.18);
  color: #fff;
  cursor: pointer;
}
.vc-btn:hover { background: rgba(255, 255, 255, 0.28); }
.vc-btn.active { background: #fff; color: #111; }
.vc-btn.end-btn { background: #dc2626; }
.vc-btn.end-btn:hover { background: #b91c1c; }
.vc-btn:focus-visible { outline: 2px solid #fff; outline-offset: 2px; }
</style>
