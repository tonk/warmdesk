# Resume notes — guest calls, meetings and LiveKit connection errors

Written 2026-12-18 so the work can be picked up on another computer.
Repository state: everything described here is committed and pushed up to **v0.65.1**.

## What was built (v0.64.0 – v0.65.1)

- **Guest links for calls** (v0.64.0): someone without a WarmDesk account joins a group call
  through an expiring link. `CallGuestLink` model (token stored as SHA-256), create/list/revoke
  endpoints under `/conversations/:id/guest-links`, public rate-limited `GET /guest/call/:token`
  and `POST /guest/call/:token/join`, page `GuestCallView.vue` at `/guest-call/:token`.
- **Chat per guest link** (v0.64.0): `allow_chat`, off by default, one link per invitee; enforced by
  LiveKit through `canPublishData`; ephemeral chat over the data channel.
- **Guest names** (v0.64.0): guests get a `· Guest` badge, same-named guests are numbered
  (`utils/callGuestLabels.js`).
- **Meeting button** (v0.65.0): a button in every conversation header that opens the LiveKit room
  alone (also in 1:1 chats) and opens the guest-link popover by itself (`startMeeting` in
  `DirectMessagesView.vue`).
- **Call errors say why** (v0.65.1): `utils/livekitErrors.js` classifies connect errors; silent
  failures fixed; CSP `connect-src` includes the `livekit_url` origin so LiveKit's `/rtc/validate`
  probe works. Admin guide has a troubleshooting table.
- Also fixed on the way: logged-out visitors on `/register`, `/forgot-password`, `/reset-password`
  were redirected to `/login` (`PUBLIC_PATHS` in `api/client.js`).

Developer documentation for all of this is in `CLAUDE.md` (sections *Call guest links*, *Security
hardening → Response headers*) and the Cursor rules file.

## The open problem: calls do not connect on warmdesk.smartowl.nl

Diagnosis (read from `~warmdesk/warmdesk.yaml` on `toolbox`; only the LiveKit lines):

- `livekit_url: wss://livekit.ansiblelab.nl`, `livekit_room_prefix: "toolbox"`,
  `base_url: https://warmdesk.smartowl.nl`. Key and secret are set.
- The host `livekit.ansiblelab.nl` presents the certificate **`*.smartowl.nl`**, which does not cover
  `ansiblelab.nl`, so browsers and the desktop app refuse the connection ("cannot connect").
- The name resolves to `85.10.144.65` (IPv4) and `2a01:7c8:bb0d:c4:5054:ff:fe59:9118` (IPv6).
- Port 443 on that address is an **unrelated nginx 1.20.1 site** ("Index of /", `/rtc` and `/rtc/validate`
  both 404): there is **no nginx vhost proxying `livekit.ansiblelab.nl` to LiveKit**. LiveKit itself
  answers (HTTP 200) on `85.10.144.65:7880`, plain http/ws. The nginx on `toolbox` has no LiveKit
  config either (`/etc/nginx/conf.d`: default, git, orbitron, tickets, timetrack, vault, warmdesk).

Ways to fix (Ton's infrastructure, not changed yet). Both parts are needed: a name the certificate
covers, and a proxy that forwards it to LiveKit with WebSocket upgrades:

1. Use a name under `smartowl.nl` (e.g. `livekit.smartowl.nl`, covered by the `*.smartowl.nl`
   certificate) pointing at the LiveKit host, and on that host's nginx add a server block for it:
   `listen 443 ssl; server_name livekit.smartowl.nl;` with the wildcard certificate and
   `location / { proxy_pass http://127.0.0.1:7880; proxy_http_version 1.1;
   proxy_set_header Upgrade $http_upgrade; proxy_set_header Connection "upgrade";
   proxy_set_header Host $host; proxy_read_timeout 3600s; }`.
   Then `livekit_url: wss://livekit.smartowl.nl` in `warmdesk.yaml` and restart WarmDesk.
2. Or get a certificate for `livekit.ansiblelab.nl` and add the same server block for that name.

Test it with curl (a healthy setup: step 2 without `-k` gives `200` and `OK`, step 3 gives `101`
or `400`/`401` from LiveKit, never an nginx 404):

```bash
H=livekit.smartowl.nl                                   # the name in livekit_url
getent ahosts $H                                        # 1. DNS
curl -sS -i https://$H/                                 # 2. certificate + LiveKit: HTTP/2 200, body "OK"
curl -sS -i -H "Connection: Upgrade" -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
  https://$H/rtc                                        # 3. WebSocket path reaches LiveKit
echo | openssl s_client -connect $H:443 -servername $H 2>/dev/null \
  | openssl x509 -noout -subject -ext subjectAltName    # 4. which names the certificate covers
curl -sS -m 5 -o /dev/null -w "%{http_code}\n" http://85.10.144.65:7880/   # 5. LiveKit itself (direct)
```

Then also check on the LiveKit host: TCP 7881 and the UDP range open, `rtc.use_external_ip: true`
(or `node_ip`) behind NAT, and that the proxy passes WebSocket upgrades.

## To do next

- [ ] Fix the LiveKit certificate/hostname (above), then try a meeting again.
- [ ] Upgrade the server on `warmdesk.smartowl.nl` to **v0.65.1** (the CSP change is server-side; the
      guest-link endpoints need >= v0.64.0).
- [ ] Rebuild the AppImage from v0.65.1 (`make appimage`) to get the new messages in the desktop app.
      The last AppImage was built on Fedora 44 and bundles `libgstwebrtc.so`; CLAUDE.md says Ubuntu 24.04
      is the supported build host (portability to other distributions).
- [ ] **Unverified on a Tauri desktop build:** the `PUBLIC_PATHS` redirect fix in `frontend/src/api/client.js`
      (v0.64.0). Check login and a logged-out start in `npm run tauri:dev` or the AppImage. The v0.64.0
      release notes say it is unverified.
- [ ] Not done, by choice: a text-chat equivalent of the guest link (guest link to one conversation);
      the meeting button does not ring other members of the conversation; guest chat settings cannot
      be changed after a guest has joined (revoke and issue a new link).

## How the work was tested (recipe, the scripts themselves were in a scratch directory)

- LiveKit dev server: `podman run -d --rm --name wd-lk-test --network host docker.io/livekit/livekit-server:latest --dev --bind 127.0.0.1`
  (dev keys `devkey` / `secret`).
- WarmDesk against it: build `backend`, run with `PORT=8080 JWT_SECRET=<32+ chars> DB_DSN=<tmp>.db
  WEB_DIR=frontend/dist ALLOWED_ORIGINS=http://localhost:8080 LIVEKIT_URL=ws://127.0.0.1:7880
  LIVEKIT_API_KEY=devkey LIVEKIT_API_SECRET=secret`; register users `alice` (first = admin), `bob`,
  `carol`; create a group conversation "Test Call" and a 1:1 conversation.
- Browser: Playwright (`frontend/node_modules/@playwright/test`) with Chromium args
  `--use-fake-ui-for-media-stream --use-fake-device-for-media-stream` and camera/microphone permissions;
  one context per member and per guest. LiveKit keeps closed browsers as participants for a while,
  so wait ~30 s between runs or tile counts show ghosts.
- Failure cases reproduced by changing `LIVEKIT_URL`/secret: `ws://127.0.0.1:1` (nothing listening),
  `wss://livekit.ansiblelab.nl` (wrong certificate), a wrong secret (token rejected). Toasts disappear
  after a few seconds: poll for them instead of waiting.
- Unit tests: `cd frontend && npm test`, `cd backend && go test ./...`.

## Releases (all pushed to `origin` and `home`)

| Version | Contents |
|---|---|
| v0.64.0 | Guest links, chat per link, guest labels, public-page redirect fix |
| v0.65.0 | Meeting button |
| v0.65.1 | Call errors say why, silent failure fixed, CSP for LiveKit, troubleshooting table |

Release procedure: `.claude/commands/release.md` (push `main` and the tag to both `origin` and `home`).

---

## The last message of the session (summary given to Ton)

The error messages now say why a call failed, and I found why yours fails.

**Why your calls fail** — the URL is `wss://livekit.ansiblelab.nl` with key and secret set, but that host
presents the certificate for `*.smartowl.nl`, which does not cover `ansiblelab.nl`, so browsers and the
desktop app refuse the connection. Fix: use a name under `smartowl.nl` (e.g. `livekit.smartowl.nl`) pointing
at the same host and set `livekit_url` to match, or get a certificate for `livekit.ansiblelab.nl`. Later
curl checks showed a second problem: port 443 on that address is an unrelated nginx site with no LiveKit
proxy (LiveKit itself answers on port 7880), so the name also needs an nginx server block that forwards to
LiveKit with WebSocket upgrades (see above).

**What changed in the code** — the toast now says one of: cannot connect to the call server (with host, also
what a wrong certificate looks like), the call server rejected the login (key/secret mismatch), connected but
the audio/video connection failed (ports), no WebRTC support, or microphone access denied. Tested in the
browser for three real cases including the real URL. The CSP also blocked LiveKit's reason request, so a wrong
key looked like "unreachable"; the policy now allows the address of `livekit_url`.
