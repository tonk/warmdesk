# WarmDesk — API Reference

## Contents

1. [Authentication](#1-authentication)
2. [Ticket API](#2-ticket-api)
3. [Helpdesk — Ticket Messages](#3-helpdesk--ticket-messages)
4. [Generic Webhook](#4-generic-webhook)
5. [Git Platform Webhooks](#5-git-platform-webhooks)
   - [Gitea / Forgejo](#51-gitea--forgejo)
   - [GitHub](#52-github)
   - [GitLab](#53-gitlab)
6. [Card References](#6-card-references)
7. [Response Formats](#7-response-formats)
8. [Invoices](#8-invoices)
9. [Invoice Templates](#9-invoice-templates)
10. [Customer Contacts](#10-customer-contacts)
11. [Time-Tracking Timer](#11-time-tracking-timer)
12. [Time Overviews](#12-time-overviews)

See also: [Interactive API (Swagger UI)](#interactive-api-swagger-ui) · [Bruno Collection](#bruno-collection)

---

## Interactive API (Swagger UI)

WarmDesk ships with a full Swagger UI at:

```
http://<your-server>:8080/swagger/index.html
```

The interactive documentation lists every endpoint, shows request/response
schemas, and lets you try requests directly from the browser. A valid JWT
Bearer token (obtained from `POST /api/v1/auth/login`) can be entered via the
**Authorize** button to authenticate requests.

Access to the Swagger UI itself requires authentication: log in to WarmDesk
first (the session cookie is used) with either an **admin** account or an
account with the dedicated **API docs** global role (`apidocs`, assignable under
Admin → Users). The `apidocs` role grants read access to the documentation only —
no boards, chat, helpdesk or time tracking. Anonymous browser requests are
redirected to the login page; everyone else receives `403`.

---

## Bruno Collection

A [Bruno](https://www.usebruno.com/) API collection covering all major endpoints
is included at `docs/bruno/`. Bruno is an open-source API client that stores
collections as plain text files — no account or cloud sync required.

**Opening the collection:**

1. Install Bruno from [usebruno.com](https://www.usebruno.com/)
2. Open Bruno → **Open Collection** → select the `docs/bruno/` directory
3. Select the **local** or **production** environment from the top-right dropdown
4. In the left sidebar open the **auth** folder, click **Login**, and press
   **Send** — the `token` variable is set automatically and all other requests
   will use it immediately

**Environments:**

| Environment | Base URL |
|---|---|
| `local` | `http://localhost:8080` — pre-filled with demo credentials |
| `production` | Your production instance URL |

**Folders in the collection:**

| Folder | Contents |
|---|---|
| `auth` | Login, register, refresh, current user, API keys |
| `system` | Server version, public settings |
| `projects` | CRUD, members, labels, star/unstar |
| `columns` | CRUD |
| `cards` | CRUD, move, transfer to another project, comments, checklist, labels, history, cross-references |
| `scrum` | Backlog, sprints (create/start/complete), releases |
| `charts` | Velocity, burndown, burnup, CFD, cycle time, throughput, release burndown |
| `topics` | List, create, get, reply |
| `reports` | Time report, time entries |
| `helpdesk` | Customer ticket list, ticket detail, messages, tags, links, macros |
| `helpdesk-admin` | SLA policies, macros, checklist templates |
| `helpdesk-inbox` | Inbox list, inbox ticket detail, move, spam |
| `customers` | Invoice CRUD, invoice send/credit-note/PDF, customer contacts |
| `invoices` | Global invoice list |
| `invoice-templates` | List, create, update, delete invoice templates (admin) |
| `admin` | User management, system settings, backup |
| `ticket-api` | Create card, add comment, move card, transfer card to another project (API key auth) |
| `timer` | Time-tracking timer: status, targets, start, stop, cancel |

---

## 1. Authentication

### JWT (browser / SPA)

Most endpoints require a valid JWT access token passed as a Bearer token in the
`Authorization` header:

```
Authorization: Bearer <access_token>
```

Tokens are issued by `POST /api/v1/auth/login` and expire after 15 minutes.
The frontend refreshes them silently via `POST /api/v1/auth/refresh` using the
7-day refresh token.

When the administrator requires MFA and the user has not set up an
authenticator app yet, a token only reaches `GET /auth/me`,
`PUT /auth/me/password`, `GET /auth/mfa/setup` and `POST /auth/mfa/enable`;
everything else answers `403` with `{"code": "mfa_setup_required"}`.
`GET /auth/me` then includes `"mfa_setup_required": true`. API keys are not
affected.

A TOTP code is accepted once: the same code, or one from an earlier time
step, is refused on a second login. Changing the e-mail address with
`PUT /auth/me` needs the current password as `current_password`; without it
the call answers `403` with `{"code": "current_password_required"}`.

`GET /api/v1/system/settings` needs no login and returns only what the login
page and app shell need (registration, locale/theme defaults, company name
and logo, MFA and password policy). Company address, VAT/CoC numbers, bank
details and invoice defaults are admin-only: `GET /api/v1/admin/system`.

### API Keys (automation / CI-CD)

There are two kinds of key, both acting as the user who created them:

- **Personal keys** (**User Settings → API Keys**, or the API call below) work
  across all your projects.
- **Project keys** (**Project Settings → API Keys**) are locked to one project
  and only work on routes that contain that project's slug
  (`/api/v1/projects/{slug}/...`, `/api/v1/ticket/{slug}/...`); anything else
  returns `key is scoped to a specific project`. A transfer to another project
  (`.../cards/{cardId}/transfer`) also needs the key to be valid for the
  *target* project, so a project key can never write outside its own project —
  transferring a card needs a personal key.

Create a personal key via the API while authenticated with a JWT:

```bash
curl -X POST http://localhost:8080/api/v1/auth/api-keys \
  -H "Authorization: Bearer <your_jwt_token>" \
  -H "Content-Type: application/json" \
  -d '{"name": "my-ci-key"}'
```

The response includes the full key (prefixed `cwk_...`) — **it is only shown
once**. Subsequent list calls only return the key prefix.

Administrators creating a key for a user (`POST /api/v1/admin/users/{id}/api-keys`)
can pass `"expires_at": "2027-01-01T00:00:00Z"`; after that moment the key
answers `401 API key expired`. Keys without `expires_at` do not expire. The
migration importer gives its temporary per-author keys a 24-hour expiry.

Pass the key in the `X-API-Key` header:

```
X-API-Key: <key>
```

Tools that can only set the `Authorization` header (e.g. Prometheus) can use
`Authorization: ApiKey <key>` instead. Keys in a query parameter
(`?api_key=`) are not accepted.

API keys work on all authenticated endpoints, not just the Ticket API.

---

## 2. Ticket API

The Ticket API lets CI/CD pipelines and external tools read cards, create and
update cards, add comments, and move cards (also to another project) without a user account. All endpoints sit
under `/api/v1/ticket/` and require API key authentication. The read endpoints
(`GET`) need only viewer access to the project and never modify anything.

**Addressing cards and lanes**

- `{cardId}` in a path is either the card's numeric `id` or its key, e.g.
  `ANSI-12` (prefix case-insensitive). A key or id from another project always
  returns `404`. A card that was moved to another project keeps answering to
  its old key in its new project (see [Card References](#6-card-references));
  asking for it in the old project returns `404` with `moved_to` (the new key)
  and `project` (the new slug), when the key's user can see that project.
- Wherever a lane is expected (create, move), send either `column_id` (number)
  or `column` (lane name, case-insensitive) — not both.

### List columns (lanes)

```
GET /api/v1/ticket/{projectSlug}/columns
```

**Response** `200 OK` — array of `Column` objects (`id`, `name`, `position`,
`color`, `wip_limit`), ordered left to right. Use the `id` values as
`column_id` for the create/move/list endpoints.

### List cards

```
GET /api/v1/ticket/{projectSlug}/cards
```

| Query param | Type | Notes |
|-------------|------|-------|
| `column_id` | number | Only cards in this column |
| `column` | string | Only cards in the column with this name (case-insensitive), e.g. `Backlog` |
| `include_closed` | bool | `true` to also return closed cards (default: open cards only) |

An unknown `column_id`/`column` returns `400 column not found in project`.

**Response** `200 OK` — array of `Card` objects ordered by column, then
position within the column. Each card includes `column_name` and `key`
(e.g. `ANSI-12`), plus `priority`, `story_points`, `time_spent_minutes`,
`due_date`, `labels`, `tags`, `assignees`, and `epic` — enough to size the
work in a lane.

```bash
curl -s -H "X-API-Key: $API_KEY" \
  "https://warmdesk.example.com/api/v1/ticket/my-project/cards?column=Backlog"
```

### Get a card

```
GET /api/v1/ticket/{projectSlug}/cards/{cardId}
```

**Response** `200 OK` — a single card (same shape as above) with its
`comments` included, oldest first.

### Create a card

```
POST /api/v1/ticket/{projectSlug}/cards
```

**Body**

```json
{
  "title":       "Deploy v1.2.3 to production",
  "description": "Automated deploy triggered by tag v1.2.3",
  "column":      "Backlog",
  "priority":    "high"
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `title` | string | yes | Card title |
| `column_id` / `column` | number / string | one of them | Target lane by id, or by name (case-insensitive) |
| `description` | string | no | Markdown body |
| `priority` | string | no | `none` (default), `low`, `medium`, `high`, `critical` |
| `start_date` / `due_date` | string | no | `YYYY-MM-DD` or RFC 3339; due must not be before start |
| `story_points` | integer | no | Non-negative |

Invalid values return `400` and nothing is created. Unrecognised fields are
ignored here (unlike the update endpoint), so existing callers keep working.

**Response** `201 Created` — the created card in the same shape as
`GET /cards/{cardId}` (including `key` and `column_name`).

### Add a comment

```
POST /api/v1/ticket/{projectSlug}/cards/{cardId}/comments
```

**Body**

```json
{
  "body": "Pipeline passed all tests. Deployment started."
}
```

**Response** `201 Created` — the created comment object.

### Update a card

```
PATCH /api/v1/ticket/{projectSlug}/cards/{cardId}
```

A **partial update**: only the fields present in the body change; a field you
leave out keeps its current value. `{cardId}` is the card's `id` or key
(`ANSI-12`). Requires member access. Lane and position are changed with
`/move`, not here.

**Body** — any combination of:

| Field | Type | Notes |
|-------|------|-------|
| `title` | string | Must not be empty |
| `description` | string | Markdown |
| `priority` | string | One of `none`, `low`, `medium`, `high`, `critical` |
| `closed` | boolean | `true` closes the card (sets `closed_at`), `false` reopens it |
| `start_date` | string \| null | `YYYY-MM-DD` or RFC 3339; `null` clears it |
| `due_date` | string \| null | Same; must not be before `start_date` (checked against the card's resulting dates) |
| `story_points` | integer \| null | Non-negative; `null` clears it |

A plain `YYYY-MM-DD` date is stored as midnight UTC. Dates come back as RFC
3339 timestamps (e.g. `"2026-09-24T00:00:00Z"`), the same as every other card
endpoint.

```bash
curl -X PATCH \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"priority": "medium", "start_date": "2026-09-24"}' \
  "https://warmdesk.example.com/api/v1/ticket/my-project/cards/ANSI-4"
```

**Response** `200 OK` — the updated card in the same shape as
`GET /cards/{cardId}` (with `key`, `column_name`, and `comments`). Changes are
recorded in the card's activity history under the API key's user and pushed
live to open boards.

**Errors** (`{"error": "..."}`)

| Status | When |
|--------|------|
| `400` | Invalid JSON, unknown field, empty title, unknown priority, non-boolean `closed`, unparseable date, `due_date` before `start_date`, negative/non-integer `story_points`. Nothing is changed when any field is invalid. |
| `401` | Missing or invalid API key |
| `403` | The key's user has less than member access |
| `404` | The card doesn't exist or belongs to another project |

### Move a card to a column

```
PATCH /api/v1/ticket/{projectSlug}/cards/{cardId}/move
```

**Body**

```json
{
  "column":   "Done",
  "position": 1000
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `column_id` / `column` | number / string | one of them | Target lane by id, or by name (case-insensitive) |
| `position` | number | no | Sort order within the column; omit to append at the end |

**Response** `200 OK` — the moved card in the same shape as
`GET /cards/{cardId}` (including `key` and `column_name`).

### Move or copy a card to another project

```
POST /api/v1/ticket/{projectSlug}/cards/{cardId}/transfer
```

**Body**

```json
{
  "target_project": "operations",
  "column":         "Backlog"
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `target_project` | string | yes | Slug of the target project |
| `column_id` / `column` | number / string | one of them | Lane in the *target* project, by id or by name (case-insensitive) |
| `action` | string | no | `move` (default) or `copy` |
| `sub_cards` | string | no | `move` (default): sub-cards move along; `detach`: they stay behind and lose their parent |

A **move** keeps the card itself, so its comments, checklist, attachments,
history, git links, ticket links, card references and time spent come along.
What changes:

- The card gets the next number in the target project (`PRJ-12` becomes e.g.
  `OPS-47`). The old key keeps resolving everywhere a key is accepted
  (Ticket API, git webhooks, card references, ticket links). The numeric
  card `id` does not change, but paths are per project: after the move, use
  the target project's slug (`/ticket/{target}/cards/{id}` or
  `/ticket/{target}/cards/PRJ-12`). Paths under the old project return `404`.
- Labels are matched by name (case-insensitive) onto the target project's
  labels; missing ones are created there with the same colour.
- Epic and sprint membership are cleared — both belong to the source project.
- Assignees and watchers who cannot see the target project are removed.
- Sub-cards that move along land in the target lane of the same name as their
  current lane, or else in the requested lane. A parent card in the source
  project is detached from the moved card.
- The card history records a `project_moved` event (`PRJ-12 → OPS-47`).

A **copy** creates a new card with the title, description, priority, due date
and tags; the original stays where it is.

**Response** `201 Created` — the card in the target project in the same shape
as `GET /cards/{cardId}`; `key` is the new key.

| Status | Cause |
|--------|-------|
| `400` | Missing `target_project` or lane, unknown lane, unknown field, invalid `action`/`sub_cards`, or a move within the same project (use `/move`) |
| `403` | Less than member access to either project, or a project key (these are limited to one project, so a transfer needs a personal key) |
| `404` | Card or target project not found |

The same operation is available for sessions and personal keys as
`POST /api/v1/projects/{projectSlug}/cards/{cardId}/transfer` with
`target_project_slug`, `column_id` (number only), `action` (required) and
`sub_cards`; it returns the card plus `key`, `previous_key` and
`moved_sub_card_ids`.

### Example: full CI pipeline workflow

```bash
API_KEY="cwk_a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6"
BASE="https://warmdesk.example.com/api/v1/ticket"
PROJECT="my-project"

# 1. Create a deploy card in the Backlog lane
CARD=$(curl -s -X POST "$BASE/$PROJECT/cards" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"title":"Deploy v1.2.3","column":"Backlog","priority":"high"}')

CARD_KEY=$(echo "$CARD" | jq -r .key)   # e.g. PRJ-42; the numeric .id works too

# 2. Move it to "In Progress"
curl -s -X PATCH "$BASE/$PROJECT/cards/$CARD_KEY/move" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"column": "In Progress"}'

# 3. After tests pass, comment, move to Done, and close it
curl -s -X POST "$BASE/$PROJECT/cards/$CARD_KEY/comments" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"body":"All tests passed. Deployed to production."}'

curl -s -X PATCH "$BASE/$PROJECT/cards/$CARD_KEY/move" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"column": "Done"}'

curl -s -X PATCH "$BASE/$PROJECT/cards/$CARD_KEY" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"closed": true}'
```

---

## 3. Helpdesk — Ticket Messages

All ticket message endpoints are under `/api/v1/customers/:customerId/tickets/:ticketId/messages` and require the `helpdesk_enabled` feature flag (or the `customer` global role) and customer access.

### Post a message

```
POST /api/v1/customers/{customerId}/tickets/{ticketId}/messages
```

**Body**

```json
{
  "body":       "We have reproduced the issue and are working on a fix.",
  "is_private": false
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `body` | string | yes | Message text; Markdown supported |
| `is_private` | bool | no | Default `false`. When `true`, the message is an internal note: not emailed to the ticket's original sender and hidden from users with the `customer` global role. Users with the `customer` global role cannot set this field — it is silently reset to `false`. |
| `parent_id` | number | no | ID of another message on the same ticket to reply to (threaded reply) |

**Response** `201 Created` — the created message object.

```json
{
  "id": 42,
  "ticket_id": 7,
  "user_id": 3,
  "body": "We have reproduced the issue and are working on a fix.",
  "from_name": "",
  "email_sent": true,
  "is_private": false,
  "created_at": "2025-06-01T10:15:00Z",
  "updated_at": "2025-06-01T10:15:00Z",
  "user": { "id": 3, "display_name": "Sarah Chen", "username": "demo.sarah" },
  "attachments": []
}
```

`email_sent` is `true` when an email reply was dispatched to the ticket's original sender. It is always `false` for private messages.

### Inbox messages

The same body schema applies to inbox (unassigned) tickets:

```
POST /api/v1/tickets/inbox/{ticketId}/messages
```

### Access by role

| Global role | Can read messages | Can post messages | Can post private messages |
|---|---|---|---|
| `admin` | ✓ all | ✓ | ✓ |
| `user` / `viewer` | ✓ all | ✓ | ✓ |
| `customer` | ✓ public only | ✓ | ✗ (silently downgraded) |
| `metrics` / `backup` | ✗ | ✗ | ✗ |

---

## 4. Generic Webhook

The generic webhook accepts plain JSON and posts a formatted message to the
project chat. Use it for any custom automation that doesn't fit a specific git
platform.

### Setup

1. In **Project Settings → Webhooks**, click **Create Webhook**, set the type
   to **Generic (plain JSON)**, and give it a name.
2. Copy the token shown once on creation.

### Sending a message

```
POST /api/v1/webhooks/{token}
Content-Type: application/json
```

**Body**

```json
{
  "text":     "Build #42 passed in 2m 13s",
  "username": "CI Bot"
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `text` | string | yes | Message body; Markdown is supported |
| `username` | string | no | Bot display name; defaults to the webhook name |

**Response** `201 Created`

```json
{ "ok": true }
```

### Example: send from a shell script

```bash
curl -s -X POST https://warmdesk.example.com/api/v1/webhooks/TOKEN \
  -H "Content-Type: application/json" \
  -d '{"text":"**Build passed** — [view run](https://ci.example.com/build/42)","username":"GitHub Actions"}'
```

---

## 5. Git Platform Webhooks

Payloads larger than 5 MB are refused with `413`.

Every Git webhook has two values, both shown once when it is created or
regenerated: the **token** in the URL, which identifies the webhook, and a
separate **secret** that the Git platform uses to sign each request. Knowing
the URL is therefore not enough to post events. Git webhooks created before
v0.57.0 have no secret and keep accepting unsigned requests (a signature, if
sent, is checked against the URL token as before); **Regenerate** gives such
a webhook a secret, after which the new values must be entered on the Git
platform.

Git platform webhooks do two things simultaneously:

1. **Post a formatted chat message** to the project chat whenever a push,
   pull request, merge request, or issue event arrives.
2. **Create card links** when a commit message, PR title, or issue title
   contains a card reference (e.g. `PRJ-42`). The linked event appears in the
   **Git Links** section of the card detail.

### 5.1 Gitea / Forgejo

**Endpoint**

```
POST /api/v1/gitea-webhook/{token}
```

**Setup**

1. Create a webhook of type **Gitea / Forgejo** in Project Settings.
2. In your Gitea or Forgejo repository, go to
   **Settings → Webhooks → Add Webhook → Gitea** and set:
   - Target URL: `https://warmdesk.example.com/api/v1/gitea-webhook/{token}`
   - Content type: `application/json`
   - Secret: the **secret** shown when the webhook was created (required —
     requests without a valid `X-Gitea-Signature`/`X-Forgejo-Signature` are
     refused)
   - Trigger: select all events, or at minimum: *Push*, *Issues*,
     *Pull Request*, *Issue Comment*, *Pull Request Review Comment*,
     *Create*, *Delete*, *Release*

**Supported events**

| `X-Gitea-Event` | Chat message content |
|-----------------|----------------------|
| `push` | Pusher, branch, commit list (up to 5) |
| `issues` | Author, action (opened/closed/etc.), issue title |
| `issue_comment` | Commenter, issue reference, comment preview |
| `pull_request` | Author, action, PR title |
| `pull_request_review_comment` | Reviewer, PR title, comment preview |
| `create` | Author, ref type, ref name |
| `delete` | Author, ref type, ref name |
| `release` | Author, release name |
| `fork` | Forker |

**Signature verification**

Gitea/Forgejo optionally sign payloads with HMAC-SHA256 in the
`X-Gitea-Signature` / `X-Forgejo-Signature` header. If no signature header is
present the request is still accepted (the URL token authenticates it). If a
signature is present it is verified against the webhook token.

---

### 5.2 GitHub

**Endpoint**

```
POST /api/v1/github-webhook/{token}
```

**Setup**

1. Create a webhook of type **GitHub** in Project Settings.
2. In your GitHub repository, go to
   **Settings → Webhooks → Add webhook** and set:
   - Payload URL: `https://warmdesk.example.com/api/v1/github-webhook/{token}`
   - Content type: `application/json`
   - Secret: the **secret** shown when the webhook was created (required —
     requests without a valid `X-Hub-Signature-256` are refused)
   - Events: choose **Let me select individual events** and enable at minimum:
     - Pushes
     - Pull requests
     - Issues

**Supported events**

| `X-GitHub-Event` | Chat message content |
|------------------|----------------------|
| `push` | Pusher, branch, commit list (up to 5) |
| `pull_request` | Author, action (opened / closed / merged), PR title |
| `issues` | Author, action (opened / closed / etc.), issue title |
| `create` | Author, ref type, ref name |
| `delete` | Author, ref type, ref name |
| `ping` | Acknowledged silently (no chat message) |

**Card link extraction**

Card links are created from:
- Each commit message in a `push` event
- The PR title in a `pull_request` event
- The issue title in an `issues` event

The PR status is set to `merged` if `pull_request.merged` is `true`; otherwise
`open` or `closed` reflects `pull_request.state`.

---

### 5.3 GitLab

**Endpoint**

```
POST /api/v1/gitlab-webhook/{token}
```

**Setup**

1. Create a webhook of type **GitLab** in Project Settings.
2. In your GitLab repository, go to **Settings → Webhooks** and set:
   - URL: `https://warmdesk.example.com/api/v1/gitlab-webhook/{token}`
   - Secret token: the **secret** shown when the webhook was created
     (required; GitLab sends it in `X-Gitlab-Token`)
   - Trigger: enable at minimum **Push events**, **Merge request events**, and
     **Issues events**

**Supported events**

| `object_kind` | Chat message content |
|---------------|----------------------|
| `push` | Pusher, branch, commit list (up to 5) |
| `merge_request` | Author, action (open / close / merge), MR title |
| `issue` | Author, action (open / close / reopen), issue title |

**Card link extraction**

Card links are created from:
- Each commit message in a `push` event
- The merge request title (`object_attributes.title`) in a `merge_request` event
- The issue title (`object_attributes.title`) in an `issue` event

The merge request reference uses the internal IID (`!42`); issues use `#42`.

---

## 6. Card References

A card reference is a string in the format `PREFIX-NUMBER` where:

- `PREFIX` is the project's 1–10 uppercase letter or digit key (e.g. `PRJ`, `WEB`, `API`)
- `NUMBER` is the card's sequential number within the project (e.g. `42`)

Examples: `PRJ-1`, `WEBAPP-99`, `API-200`

When a card moves to another project it is renumbered there, and its old
reference is kept as an alias: `PRJ-42` keeps pointing at the card after it
became `OPS-7`, so references in old commit messages and tickets still work.
A card that moves several times answers to all of its former references.

The prefix is auto-generated from the project name when the project is created
(first letters of each word, padded to 3 characters). It is visible in the card
reference badge at the top of the card detail.

### Using references in git

Include a card reference anywhere in a commit message, PR title, or issue title
and WarmDesk will create a link automatically when the webhook event arrives:

```
git commit -m "Fix login redirect loop — closes PRJ-42"
git commit -m "WIP: PRJ-55 add pagination"
```

Multiple references in the same message are all linked:

```
git commit -m "PRJ-10 PRJ-11: refactor auth middleware"
```

### Card link data

Each linked event stores:

| Field | Contents |
|-------|----------|
| `platform` | `github`, `gitlab`, `gitea`, or `forgejo` |
| `link_type` | `commit`, `pr`, or `issue` |
| `reference` | Commit SHA (full) or PR/issue number |
| `title` | Commit first line or PR/issue title |
| `url` | Direct link to the event on the platform |
| `author` | Display name or username of the author |
| `status` | `open`, `closed`, or `merged` |
| `repo_name` | `owner/repo` full path |

---

## 7. Response Formats

### Success

All successful responses return JSON. Creation responses use `201 Created`;
queries and updates use `200 OK`.

### Errors

All error responses return JSON with an `error` key:

```json
{ "error": "project not found" }
```

Common status codes:

| Code | Meaning |
|------|---------|
| `400` | Bad request — missing or invalid field |
| `401` | Unauthorized — missing or invalid token / API key |
| `403` | Forbidden — insufficient role |
| `404` | Not found |
| `429` | Too many requests — rate limit exceeded (auth, message-send, password-reset, and media-proxy endpoints) |
| `500` | Internal server error |

### Dates

All dates and timestamps are returned as ISO 8601 strings in UTC:
`2026-03-29T14:05:00Z`

---

## 8. Invoices

Invoices are linked to customers. All endpoints require authentication and the
user must have access to the customer (`CustomerAccess` row, group-based access,
or the global `admin` role).

### List invoices for a customer

```
GET /api/v1/customers/{customerId}/invoices
```

Returns all invoices for the customer, newest first.

**Response** `200 OK`

```json
[
  {
    "id": 1,
    "customer_id": 3,
    "invoice_number": "INV-0001",
    "period_start": "2026-05-01",
    "period_end": "2026-05-31",
    "due_date": "2026-06-15",
    "status": "sent",
    "currency": "EUR",
    "vat_rate": 21.0,
    "subtotal": 1200.00,
    "vat_amount": 252.00,
    "total": 1452.00,
    "notes": "",
    "payment_method": "",
    "credited_invoice_id": null,
    "created_at": "2026-06-01T08:00:00Z",
    "updated_at": "2026-06-01T08:00:00Z"
  }
]
```

### Get a single invoice

```
GET /api/v1/customers/{customerId}/invoices/{invoiceId}
```

Returns the invoice with its full line items array.

### Create an invoice

```
POST /api/v1/customers/{customerId}/invoices
```

**Body**

```json
{
  "period_start":    "2026-05-01",
  "period_end":      "2026-05-31",
  "due_date":        "2026-06-15",
  "vat_rate":        21.0,
  "currency":        "EUR",
  "notes":           "May services",
  "line_items": [
    { "description": "Backend development", "quantity": 20, "unit_price": 95.00, "amount": 1900.00 },
    { "description": "DevOps consulting",   "quantity": 4,  "unit_price": 110.00, "amount": 440.00 }
  ]
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `period_start` | string (date) | yes | `YYYY-MM-DD` |
| `period_end` | string (date) | yes | `YYYY-MM-DD` |
| `due_date` | string (date) | no | `YYYY-MM-DD` |
| `vat_rate` | float | no | Default 0 |
| `currency` | string | no | ISO 4217 code, e.g. `EUR` |
| `notes` | string | no | Free text; appears on the PDF |
| `line_items` | array | yes | See line item fields below |

**Line item fields**

| Field | Type | Notes |
|-------|------|-------|
| `description` | string | Row label |
| `amount` | float | **Required.** The billable amount for this row — this is what's summed into the invoice subtotal. |
| `quantity` | float | Optional, display-only — not multiplied by `unit_price` server-side |
| `unit_price` | float | Optional, display-only — not multiplied by `quantity` server-side |
| `date` | string | Optional; shown per-row on the PDF |
| `project_name` | string | Optional; shown per-row on the PDF |
| `currency` | string | Optional. If the invoice-level `currency` field is omitted, the currency of the first line item that specifies one is used for the whole invoice. |

The invoice is created in `draft` status.

**Response** `201 Created` — the created invoice object.

### Update an invoice

```
PUT /api/v1/customers/{customerId}/invoices/{invoiceId}
```

Accepts a patch-style body — all fields are optional, and only the fields you
send are updated. There is **no status restriction**: `sent` and `paid`
invoices can be edited the same as `draft` ones.

| Field | Type | Notes |
|-------|------|-------|
| `status` | string | `draft` / `sent` / `paid` (setting `credit_note` here is rejected — use the credit-note endpoint below) |
| `notes` | string | Replaces the notes text |
| `due_date` | string (date) | `YYYY-MM-DD`; omit or send empty to clear it |
| `vat_rate` | float | Recomputes `vat_amount` and `total` from the current subtotal |
| `line_items` | array | Replaces all line items and recomputes `subtotal`/`vat_amount`/`total` |
| `payment_method` | string | Free text, e.g. `bank` / `card` / `cash` / `other` |
| `payment_date` | string (date) | `YYYY-MM-DD` |
| `payment_amount` | float | Amount actually received |
| `payment_reference` | string | e.g. a bank transaction ID |

**Response** `200 OK` — the updated invoice object.

### Delete an invoice

```
DELETE /api/v1/customers/{customerId}/invoices/{invoiceId}
```

Only `draft` invoices and credit notes may be deleted; any other status
returns `400 Bad Request`.

**Response** `200 OK` — `{ "message": "deleted" }` (not `204 No Content`).

### Send an invoice (mark as sent)

```
POST /api/v1/customers/{customerId}/invoices/{invoiceId}/send
```

**Body**

```json
{
  "to":      "billing@customer.example.com",
  "subject": "Invoice INV-0001",
  "body":    "Please find your invoice attached."
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `to` | string | yes | Recipient email address |
| `subject` | string | no | Defaults to `Invoice {invoice_number}` |
| `body` | string | no | Plain-text body; defaults to a generic message |
| `body_html` | string | no | Rendered HTML version (e.g. markdown→HTML from the frontend); defaults to `<p>{body}</p>` |

Emails the invoice PDF as an attachment to `to`, and — only if the invoice is
still in `draft` status — changes its status to `sent`. Returns
`503 Service Unavailable` if SMTP is not configured.

**Response** `200 OK` — the updated invoice object.

### Create a credit note

```
POST /api/v1/customers/{customerId}/invoices/{invoiceId}/credit-note
```

Creates a new invoice that credits the original. Returns `400 Bad Request`
with `"cannot credit a draft invoice"` if the original invoice is still a
draft. The new invoice has:
- `status` set to `credit_note`
- `credited_invoice_id` set to the original invoice's ID
- Line items, subtotal, VAT amount, and total all negated from the original

The original invoice's own `status` is **not** changed — it keeps whatever
status it had (e.g. `sent`) before the credit note was created.

No body required.

**Response** `201 Created` — the new credit-note invoice object.

### Download invoice PDF

```
GET /api/v1/customers/{customerId}/invoices/{invoiceId}/pdf?lang=en
```

Returns the PDF as `application/pdf`. The `lang` query parameter selects the
PDF language (supported: `en`, `nl`, `de`, `fr`, `es`, `da`, `sv`, `nb`,
`fi`, `is`, `pt`, `it`). When it is omitted or `auto`, the requesting user's
own language is used, then the system default language — this applies to
every PDF and XLSX export that takes `lang`.

### Global invoice list

```
GET /api/v1/invoices
```

Returns invoices across all customers the requesting user has access to.

**Query parameters**

| Parameter | Type | Notes |
|-----------|------|-------|
| `customer_id` | number | Filter to a single customer |
| `status` | string | Filter by status: `draft`, `sent`, `paid`, `credit_note` |

**Response** `200 OK` — array of invoice objects (same schema as above), each
with a nested `customer` object `{ id, name }`.

---

## 9. Invoice Templates

Invoice templates let admins define reusable sets of line items and default
settings that users can apply when creating a new invoice.

### List templates

```
GET /api/v1/invoice-templates
```

Returns all templates, ordered by name. No admin role required — any
authenticated user may read templates.

**Response** `200 OK`

```json
[
  {
    "id": 1,
    "name": "Monthly Support",
    "line_items": "[{\"description\":\"Monthly support\",\"quantity\":1,\"unit_price\":500}]",
    "default_vat_rate": 21.0,
    "default_currency": "EUR",
    "notes": "Monthly retainer — 8 h included",
    "created_at": "2026-05-01T00:00:00Z",
    "updated_at": "2026-05-01T00:00:00Z"
  }
]
```

`line_items` is a JSON-encoded string. Parse it to get the array.

### Create a template (admin only)

```
POST /api/v1/admin/invoice-templates
```

**Body**

```json
{
  "name":              "Monthly Support",
  "line_items":        "[{\"description\":\"Monthly support\",\"quantity\":1,\"unit_price\":500,\"amount\":500}]",
  "default_vat_rate":  21.0,
  "default_currency":  "EUR",
  "notes":             "Monthly retainer — 8 h included"
}
```

Unlike an invoice's own `line_items` field, a template's `line_items` is a
**plain JSON-encoded string**, not a JSON array — encode it client-side before
sending (`JSON.stringify(...)`).

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `name` | string | yes | Unique display name |
| `line_items` | string | no | JSON-encoded array of line items (same schema as invoice line items) |
| `default_vat_rate` | float | no | Pre-fills the VAT rate field |
| `default_currency` | string | no | Pre-fills the currency field |
| `notes` | string | no | Default notes text for the invoice |

**Response** `201 Created` — the created template object.

### Update a template (admin only)

```
PUT /api/v1/admin/invoice-templates/{id}
```

Same body as create — `name` is still **required** on update, since it's a
full replace, not a patch.

**Response** `200 OK` — the updated template object.

### Delete a template (admin only)

```
DELETE /api/v1/admin/invoice-templates/{id}
```

**Response** `200 OK` — `{ "message": "deleted" }` (not `204 No Content`).

---

## 10. Customer Contacts

Contact persons are stored per customer and appear in the customer detail view.
They are informational — they are not WarmDesk user accounts.

### List contacts

```
GET /api/v1/customers/{customerId}/contacts
```

**Response** `200 OK`

```json
[
  {
    "id": 1,
    "customer_id": 3,
    "name": "Alice Bakker",
    "email": "alice@example.com",
    "phone": "+31 20 123 4567",
    "department": "Procurement",
    "is_primary": true,
    "created_at": "2026-05-01T00:00:00Z",
    "updated_at": "2026-05-01T00:00:00Z"
  }
]
```

### Create a contact

```
POST /api/v1/customers/{customerId}/contacts
```

**Body**

```json
{
  "name":       "Alice Bakker",
  "email":      "alice@example.com",
  "phone":      "+31 20 123 4567",
  "department": "Procurement",
  "is_primary": true
}
```

| Field | Type | Required | Notes |
|-------|------|----------|-------|
| `name` | string | yes | Contact full name |
| `email` | string | no | Email address |
| `phone` | string | no | Phone number |
| `department` | string | no | Department or job title at the customer |
| `is_primary` | bool | no | Whether this is the primary contact; setting to `true` clears the flag on all other contacts for this customer |

**Response** `201 Created` — the created contact object.

### Update a contact

```
PUT /api/v1/customers/{customerId}/contacts/{contactId}
```

Same body as create — `name` is still **required** on update, since it's a
full replace, not a patch.

**Response** `200 OK` — the updated contact object.

### Delete a contact

```
DELETE /api/v1/customers/{customerId}/contacts/{contactId}
```

**Response** `200 OK` — `{ "message": "deleted" }` (not `204 No Content`).

---

## 11. Time-Tracking Timer

One running timer per user, kept on the server. Stopping it books the elapsed
time as ordinary time entries, so they show in the weekly grid, calendar and
reports. The `warmdesk-timer` command-line tool and the top-bar timer button in
the web interface are clients for these endpoints. Every start, stop and
cancel also sends `timer.changed` (`{"running": bool, "booked": n}`) over the
user WebSocket (`/api/v1/ws/user`), so other open clients can follow. All of them need the `time_tracking_enabled` feature (admins always
have it) and work with a session or a **personal** API key; project-scoped keys
are refused because these routes have no project in their path.

| Method | Path | Action |
|--------|------|--------|
| `GET` | `/api/v1/timer` | Running timer, or `{"running": false}` |
| `GET` | `/api/v1/timer/targets` | Projects and customers the timer can be started on |
| `POST` | `/api/v1/timer/start` | Start a timer (books a running one first) |
| `POST` | `/api/v1/timer/stop` | Stop and book the time |
| `DELETE` | `/api/v1/timer` | Discard the running timer; `204`, nothing booked |

### Start

```json
{ "project_id": 7, "customer_id": 3, "description": "homepage", "time_zone": "Europe/Amsterdam" }
```

| Field | Notes |
|-------|-------|
| `project_id` / `customer_id` | At least one (or `card_id`). A board project brings its own customer (another `customer_id` is a `400`); a time-tracking-only project can be combined with any customer from `/timer/targets`. |
| `card_id` | Optional board card to time. It brings its own project (a different `project_id` is a `400`); the booked entries carry `card_id`. |
| `description` | Optional; copied to every booked entry. With `card_id` and no description, the one last booked on that card is resumed, else `KEY-n title`. |
| `time_zone` | IANA zone the entries' dates and times are computed in. Default: the user's time zone setting. |

**Response** `201 Created` — `{running, timer, stopped_entries}`; `stopped_entries`
holds what was booked from a timer that was still running.

### Stop

Optional body `{ "end": "2026-09-25T17:30:00+02:00" }` books a forgotten timer up
to that moment; it must lie between the timer's start and now (`400` otherwise).

**Response** `200 OK` — the booked time entries. `404` when no timer runs.

How the time is booked:

- The duration is rounded **up** to whole 15 minutes (at least 15), counted from
  the start truncated to the minute.
- The rounded span is split at every local midnight, so each entry stays within
  one day; an entry that runs to midnight has `end_time` `"00:00"`, and a full
  day in between is `00:00`–`00:00` with 1440 minutes.
- Entries carry `start_time`/`end_time` matching their `minutes`, the timer's
  project, customer, card and description.

### Timed columns and card time

A column with `"timed": true` (`POST`/`PUT /api/v1/projects/{slug}/columns[/{id}]`)
drives the timer of whoever moves a card (`PATCH .../cards/{id}/move`): moving a
card in starts their timer on it, moving it on to an untimed column stops and
books it. The move itself never fails because of this.

`GET /api/v1/projects/{slug}/cards/{id}/time` returns the time booked on a card:

```json
{ "total_minutes": 90,
  "rows": [{ "user_id": 1, "user_name": "Ton", "description": "Refactor", "minutes": 90 }],
  "running": [{ "user_id": 2, "user_name": "Ann", "description": "Review", "started_at": "2026-11-16T09:00:00Z" }] }
```

---

## 12. Time Overviews

Read-only yearly overviews of one user's time entries, plus the settings they
need. Authenticated (session or API key), time tracking must be enabled for
the user. Every call takes `?year=YYYY` (default: the current year); admins and
time-tracking viewers may add `?user_id=` to look at someone else.

| Method | Path | Returns |
|---|---|---|
| `GET` | `/api/v1/time-entries/overview/norm` | Booked minutes against the norm per month (plus `holiday_weekdays` and `holiday_names`, date → holiday description): norm days and minutes, worked (of which travel, the declarable part of that travel `travel_declarable_minutes` and the kilometres of all entries in the month `distance`), sick, vacation, booked, `net_booked_minutes` (booked minus the non-declarable travel time, i.e. `travel_minutes - travel_declarable_minutes`), difference, `net_diff_minutes` (net booked minus the norm), booked and unbooked norm days, totals, "to date" figures and what is planned after today. Each month has `days`: one row per calendar day with the same figures plus `weekend`, `holiday`, `norm_day`, `planned` and `entries` (not on `total`) |
| `GET` | `/api/v1/time-entries/overview/travel/pdf` | The Travel overview (all four tables) as a landscape A4 PDF; takes the same parameters as the Norm PDF — `months=1` adds a page per month with travel or kilometres, listing its days |
| `GET` | `/api/v1/time-entries/overview/norm/pdf` | The same Norm overview as a landscape A4 PDF; also takes `lang` (labels, month and weekday names; omitted or `auto` = your own language), `font`, `show_page_numbers` (`0` hides them; default `1`) and `distance_unit` (`km` or `miles`, label only — default your own preference); `months=1` adds a page per month with its days |
| `GET` | `/api/v1/time-entries/overview/checks` | Findings (`overlap`, `duration_mismatch`, `time_format`, `no_times`, `missing_distance`, `no_contract`, `weekend_entries`, `day_over_norm`, `day_under_norm`, `day_without_entries`) with per-type `counts`, and the distinct descriptions per project |
| `GET` | `/api/v1/time-entries/overview/travel` | Travel time (total, own and declarable) and kilometres per month (the kilometres of every entry, not only travel — a non-travel entry adds only its `distance`), direction (`out`/`back`/`no_direction`), customer and route. Each month has `per_day`: the days with travel or kilometres, in date order, with the same figures plus `customers` and `routes` (`route`, `direction` `out`/`back`/empty; travel entries only). `net`, every month and every `per_day` row also carry `norm_minutes`, `booked_minutes`, `net_booked_minutes` and `net_diff_minutes` from the Norm overview (all booked time, not only travel) |
| `GET` | `/api/v1/time-entries/overview/vacation` | Entitlement, carry-over, used (up to today), planned, remaining, per month, and `suggested_carry_over_minutes` |
| `GET` | `/api/v1/time-entries/overview/settings` | The year's effective settings and the project categories |
| `PUT` | `/api/v1/time-entries/overview/settings` | Store the year's settings (below) |

**Rules.** A *norm day* is a Monday–Friday that is not one of the user's own
holiday entries; the norm per day is `hours_per_week / 5`. A *day* is a date with
at least one non-holiday entry, so every `days` figure counts distinct dates —
totals are never the sum of the rows. Entries count as `sick`, `vacation` or
`travel` by project; everything else is worked time, and travel is part of it.
Direction and route of a travel entry come from the description suffix
`<route> - Heen` / `<route> - Terug`.

**`PUT /settings`**

```json
{ "year": 2026,
  "hours_per_week": 40,
  "vacation_hours": 294,
  "carry_over_hours": 16,
  "categories": { "sick": [21], "vacation": [15], "travel": [13] } }
```

`hours_per_week` (above 0, up to 168) and `vacation_hours` (0–2000) are inherited by later
years without their own value. `carry_over_hours` — vacation left over from
previous years — is entered **per year** and never inherited. A key that is
left out is not touched; a `null` clears that year's own value. `categories` is optional: when present it
replaces the project mapping, `{}` returns to guessing from the project names
(Ziek/Sick, Vrij/Vacation, Reistijd/Travel).

The time report (`GET /api/v1/time-entries/report`, with its PDF and XLSX
exports) also returns `days` per group and `total_days` for the whole report.
