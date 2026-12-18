<template>
  <main class="settings-main">
      <div class="settings-container" ref="settingsRootRef">
        <div class="settings-header">
          <RouterLink :to="`/projects/${slug}`" class="btn btn-ghost btn-sm">← Back</RouterLink>
          <h1>{{ $t('project.settings') }}: {{ project?.name }}</h1>
        </div>

        <div class="settings-tabs" role="tablist" :aria-label="$t('project.settings')">
          <button :class="['tab', { active: tab === 'general' }]" @click="tab = 'general'" role="tab" :aria-selected="tab === 'general'" aria-controls="tab-panel-general" id="tab-btn-general">General</button>
          <button :class="['tab', { active: tab === 'members' }]" @click="tab = 'members'" role="tab" :aria-selected="tab === 'members'" aria-controls="tab-panel-members" id="tab-btn-members">{{ $t('project.members') }}</button>
          <button :class="['tab', { active: tab === 'labels' }]" @click="tab = 'labels'" role="tab" :aria-selected="tab === 'labels'" aria-controls="tab-panel-labels" id="tab-btn-labels">{{ $t('project.labels') }}</button>
          <button :class="['tab', { active: tab === 'apikeys' }]" @click="tab = 'apikeys'; loadApiKeys()" role="tab" :aria-selected="tab === 'apikeys'" aria-controls="tab-panel-apikeys" id="tab-btn-apikeys">{{ $t('apikeys.tab') }}</button>
          <button :class="['tab', { active: tab === 'webhooks' }]" @click="tab = 'webhooks'; loadWebhooks()" role="tab" :aria-selected="tab === 'webhooks'" aria-controls="tab-panel-webhooks" id="tab-btn-webhooks">Webhooks</button>
          <button v-if="canManageDeletedCards" :class="['tab', { active: tab === 'deletedcards' }]" @click="tab = 'deletedcards'; loadDeletedCards()" role="tab" :aria-selected="tab === 'deletedcards'" aria-controls="tab-panel-deletedcards" id="tab-btn-deletedcards">Deleted Cards</button>
        </div>

        <!-- General Tab -->
        <div v-show="tab === 'general'" class="tab-content" role="tabpanel" id="tab-panel-general" aria-labelledby="tab-btn-general" data-help-context="projectSettings.general">
          <div class="form-group">
            <label class="form-label" for="field-project-name">{{ $t('project.project_name') }}</label>
            <input id="field-project-name" class="form-input" v-model="form.name" style="max-width:400px" />
          </div>
          <div class="form-group">
            <label class="form-label" for="field-project-description">{{ $t('project.description') }}</label>
            <textarea id="field-project-description" class="form-input" v-model="form.description" rows="3" style="max-width:400px"></textarea>
          </div>
          <div class="form-group">
            <label class="form-label" for="field-project-color">{{ $t('project.color') }}</label>
            <input id="field-project-color" type="color" class="form-input" v-model="form.color" :aria-label="$t('project.color')" style="height:40px;padding:4px;width:80px" />
          </div>
          <div class="form-group">
            <label class="form-label">Avatar</label>
            <div style="display:flex;gap:8px;align-items:center;max-width:560px">
              <input class="form-input" v-model="form.avatar" placeholder="https://... or /uploads/..." style="flex:1" />
              <button type="button" class="btn btn-secondary btn-sm" @click="$refs.projectAvatarInput.click()">Upload</button>
              <button v-if="form.avatar" type="button" class="btn btn-danger btn-sm" @click="form.avatar = ''">Clear</button>
            </div>
            <input ref="projectAvatarInput" type="file" accept="image/*" style="display:none" @change="onProjectAvatarSelected" />
            <div v-if="form.avatar" class="project-avatar-preview">
              <img :src="resolveAssetUrl(form.avatar)" alt="" />
            </div>
          </div>
          <div class="form-group">
            <label class="form-label">{{ $t('project.customer') }}</label>
            <select class="form-input" v-model="form.customer_id" style="max-width:400px" @change="form.contract_id = null; loadContractsForCustomer(form.customer_id)" required>
              <option v-for="c in customers" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </div>
          <div v-if="form.customer_id" class="form-group">
            <label class="form-label">{{ $t('project.contract') }}</label>
            <select class="form-input" v-model="form.contract_id" style="max-width:400px">
              <option :value="null">—</option>
              <option v-for="con in filteredContracts" :key="con.id" :value="con.id">{{ con.name }}</option>
            </select>
          </div>
          <div class="form-group">
            <label class="form-label">{{ $t('sprint.board_type') }}</label>
            <div class="board-type-badge" :class="form.board_type">
              {{ form.board_type === 'scrum' ? $t('sprint.board_type_scrum') : $t('sprint.board_type_kanban') }}
            </div>
            <p class="form-hint">{{ $t('sprint.board_type_locked_hint') }}</p>
          </div>
          <button class="btn btn-primary" @click="saveGeneral">{{ $t('common.save') }}</button>

          <div class="danger-zone">
            <h3>Danger Zone</h3>
            <div style="display:flex;gap:8px;flex-wrap:wrap">
              <button class="btn" :class="project?.is_closed ? 'btn-secondary' : 'btn-warning'" @click="toggleClosed">
                {{ project?.is_closed ? '🔓' : '🔒' }} {{ project?.is_closed ? $t('board.reopen_board') : $t('board.close_board') }}
              </button>
              <button class="btn btn-danger" @click="confirmDelete">{{ $t('project.delete') }}</button>
            </div>
          </div>
        </div>

        <!-- Members Tab -->
        <div v-show="tab === 'members'" class="tab-content" role="tabpanel" id="tab-panel-members" aria-labelledby="tab-btn-members" data-help-context="projectSettings.members">
          <div class="section-action">
            <button class="btn btn-primary btn-sm" @click="showInvite = true; invite.userIds = []; inviteSearch = ''">+ {{ $t('project.invite_member') }}</button>
          </div>
          <table class="data-table">
            <thead>
              <tr>
                <th>Member</th>
                <th>{{ $t('project.role') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="m in members" :key="m.id">
                <td>
                  <div class="member-info-cell">
                    <div class="member-avatar-wrap">
                      <img v-if="getUserAvatar(m.user)" :src="getUserAvatar(m.user)" class="member-avatar-img" />
                      <span v-else class="member-avatar-initials" :style="getAvatarColor(m.user)">{{ getInitials(m.user) }}</span>
                    </div>
                    <div>
                      <div class="member-display-name">{{ m.user.display_name || m.user.username }}</div>
                      <small class="member-email-sub">{{ m.user.email }}</small>
                    </div>
                  </div>
                </td>
                <td>
                  <select class="form-input" style="width:auto" v-model="m.role" @change="updateRole(m)">
                    <option value="owner">{{ $t('project.roles.owner') }}</option>
                    <option value="admin">{{ $t('project.roles.admin') }}</option>
                    <option value="member">{{ $t('project.roles.member') }}</option>
                    <option value="viewer">{{ $t('project.roles.viewer') }}</option>
                  </select>
                </td>
                <td>
                  <button class="btn btn-danger btn-sm" @click="removeMember(m)">{{ $t('common.delete') }}</button>
                </td>
              </tr>
            </tbody>
          </table>

          <!-- Groups with access -->
          <div style="margin-top:28px">
            <h3 style="font-size:14px;font-weight:600;margin-bottom:10px;color:var(--color-text-muted);text-transform:uppercase;letter-spacing:.04em">{{ $t('groups.groups_with_access') }}</h3>
            <div v-if="!projectGroups.length" style="color:var(--color-text-muted);font-size:13px;margin-bottom:10px">{{ $t('groups.no_group_access') }}</div>
            <table v-else class="data-table" style="margin-bottom:12px">
              <thead>
                <tr>
                  <th>{{ $t('groups.name') }}</th>
                  <th>{{ $t('project.role') }}</th>
                  <th>{{ $t('groups.members') }}</th>
                  <th v-if="auth.isAdmin"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="g in projectGroups" :key="g.group_id">
                  <td>
                    <div class="group-cell">
                      <img v-if="groupAvatar(g.group)" :src="groupAvatar(g.group)" class="group-avatar" alt="" />
                      <strong>{{ g.group.name }}</strong>
                    </div>
                  </td>
                  <td>{{ g.role }}</td>
                  <td style="color:var(--color-text-muted);font-size:12px">
                    {{ g.members.map(m => m.user.display_name || m.user.username).join(', ') || '—' }}
                  </td>
                  <td v-if="auth.isAdmin">
                    <button class="btn btn-danger btn-sm" @click="removeGroupFromProject(g.group_id)">✕</button>
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="auth.isAdmin" style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
              <select class="form-input" v-model="addGroupId" style="flex:1;min-width:160px">
                <option value="">— {{ $t('groups.add_group') }} —</option>
                <option v-for="g in groupsNotOnProject" :key="g.id" :value="g.id">{{ g.name }}</option>
              </select>
              <select class="form-input" v-model="addGroupRole" style="width:110px">
                <option value="viewer">{{ $t('project.roles.viewer') }}</option>
                <option value="member">{{ $t('project.roles.member') }}</option>
                <option value="owner">{{ $t('project.roles.owner') }}</option>
              </select>
              <button class="btn btn-primary btn-sm" :disabled="!addGroupId" @click="addGroupToProject">{{ $t('common.add') }}</button>
            </div>
          </div>
        </div>

        <!-- API Keys Tab -->
        <div v-show="tab === 'apikeys'" class="tab-content" role="tabpanel" id="tab-panel-apikeys" aria-labelledby="tab-btn-apikeys" data-help-context="projectSettings.apiKeys">
          <p class="tab-description">{{ $t('apikeys.project_description') }}</p>
          <div class="form-group" style="max-width:400px">
            <label class="form-label">{{ $t('apikeys.key_name') }}</label>
            <input class="form-input" v-model="newKeyName" :placeholder="$t('apikeys.key_name_placeholder')" />
          </div>
          <button class="btn btn-primary btn-sm" :disabled="!newKeyName.trim()" @click="generateKey">{{ $t('apikeys.generate') }}</button>

          <div v-if="generatedKey" class="new-key-box">
            <p class="new-key-notice">{{ $t('apikeys.copy_notice') }}</p>
            <code class="new-key-value">{{ generatedKey }}</code>
            <button class="btn btn-secondary btn-sm" @click="copyKey">{{ $t('apikeys.copy') }}</button>
          </div>

          <table class="data-table" style="margin-top:24px">
            <thead>
              <tr>
                <th>{{ $t('apikeys.name') }}</th>
                <th>{{ $t('apikeys.prefix') }}</th>
                <th>{{ $t('apikeys.last_used') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="apiKeys.length === 0">
                <td colspan="4" style="text-align:center;color:var(--color-text-muted)">{{ $t('apikeys.no_keys') }}</td>
              </tr>
              <tr v-for="key in apiKeys" :key="key.id">
                <td>{{ key.name }}</td>
                <td><code>{{ key.key_prefix }}…</code></td>
                <td>{{ key.last_used_at ? formatDateTime(key.last_used_at) : '—' }}</td>
                <td><button class="btn btn-danger btn-sm" @click="revokeKey(key)">{{ $t('apikeys.revoke') }}</button></td>
              </tr>
            </tbody>
          </table>

          <div class="api-docs">
            <h3>{{ $t('apikeys.docs_title') }}</h3>
            <p>{{ $t('apikeys.docs_auth') }}: <code>X-API-Key: cwk_…</code></p>
            <p>{{ $t('apikeys.docs_card_ref', { example: (project?.key_prefix || 'PRJ') + '-12' }) }}</p>
            <div class="api-endpoint">
              <span class="method get">GET</span>
              <code>/api/v1/ticket/{{ slug }}/columns</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_columns') }}</span>
            </div>
            <div class="api-endpoint">
              <span class="method get">GET</span>
              <code>/api/v1/ticket/{{ slug }}/cards?column=Backlog&amp;include_closed=false</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_list') }}</span>
            </div>
            <div class="api-endpoint">
              <span class="method get">GET</span>
              <code>/api/v1/ticket/{{ slug }}/cards/:cardId</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_get') }}</span>
            </div>
            <div class="api-endpoint api-endpoint-gap" aria-hidden="true"></div>
            <div class="api-endpoint">
              <span class="method post">POST</span>
              <code>/api/v1/ticket/{{ slug }}/cards</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_add') }}</span>
            </div>
            <pre class="api-body">{"title": "…", "description": "…", "column": "Backlog", "priority": "high"}</pre>
            <div class="api-endpoint">
              <span class="method post">POST</span>
              <code>/api/v1/ticket/{{ slug }}/cards/:cardId/comments</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_comment') }}</span>
            </div>
            <pre class="api-body">{"body": "…"}</pre>
            <div class="api-endpoint">
              <span class="method patch">PATCH</span>
              <code>/api/v1/ticket/{{ slug }}/cards/:cardId</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_update') }}</span>
            </div>
            <pre class="api-body">{"priority": "medium", "start_date": "2026-09-24", "closed": false}</pre>
            <div class="api-endpoint">
              <span class="method patch">PATCH</span>
              <code>/api/v1/ticket/{{ slug }}/cards/:cardId/move</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_move') }}</span>
            </div>
            <pre class="api-body">{"column": "Done", "position": 1000}</pre>
            <div class="api-endpoint">
              <span class="method post">POST</span>
              <code>/api/v1/ticket/{{ slug }}/cards/:cardId/transfer</code>
              <span class="endpoint-desc">{{ $t('apikeys.docs_transfer') }}</span>
            </div>
            <pre class="api-body">{"target_project": "…", "column": "Backlog", "action": "move"}</pre>
          </div>
        </div>

        <!-- Webhooks Tab -->
        <div v-show="tab === 'webhooks'" class="tab-content" role="tabpanel" id="tab-panel-webhooks" aria-labelledby="tab-btn-webhooks" data-help-context="projectSettings.webhooks">
          <div class="form-group" style="max-width:420px">
            <label class="form-label">Webhook name</label>
            <input class="form-input" v-model="newWebhookName" placeholder="e.g. CI Bot" />
          </div>
          <div class="form-group" style="max-width:420px">
            <label class="form-label">Type <HelpIcon i18n-key="help.fields.webhook_type" align="start" /></label>
            <select class="form-input" v-model="newWebhookType">
              <option value="generic">Generic (plain JSON)</option>
              <option value="gitea">Gitea / Forgejo</option>
              <option value="github">GitHub</option>
              <option value="gitlab">GitLab</option>
            </select>
          </div>
          <button class="btn btn-primary btn-sm" :disabled="!newWebhookName.trim()" @click="createWebhook">Create Webhook</button>

          <div v-if="createdWebhookToken" class="new-key-box" style="margin-top:16px">
            <p class="new-key-notice">Copy this token now — it won't be shown again.</p>
            <code class="new-key-value">{{ createdWebhookToken }}</code>
            <button class="btn btn-secondary btn-sm" @click="copyWebhookToken">Copy</button>
            <template v-if="createdWebhookSecret">
              <p class="new-key-notice" style="margin-top:12px">Secret — enter it in the webhook settings of your Git platform. It won't be shown again either.</p>
              <code class="new-key-value">{{ createdWebhookSecret }}</code>
              <button class="btn btn-secondary btn-sm" aria-label="Copy secret" @click="copyWebhookSecret">Copy</button>
            </template>
          </div>

          <!-- Webhook setup docs -->
          <div class="webhook-docs" style="margin-top:20px">
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 14px">
              The token is generated when you click <strong>Create Webhook</strong> above and shown once.
              Use it in the URL for your platform below. Git webhooks also get a secret that signs every request.
              You can regenerate a token at any time from the table; for a Git webhook created before secrets existed,
              regenerating also gives it a secret, after which unsigned requests are refused.
            </p>

            <h4 style="margin:0 0 6px">Generic webhook</h4>
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 12px">
              <code>POST {{ baseUrl }}/api/v1/webhooks/{{ createdWebhookToken || '&lt;token&gt;' }}</code> — body: <code>{"text": "...", "username": "Bot"}</code>
            </p>

            <h4 style="margin:0 0 6px">Gitea / Forgejo</h4>
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 4px">
              In your repository go to <strong>Settings → Webhooks → Add Webhook → Gitea</strong> and set:
            </p>
            <ul style="font-size:13px;color:var(--color-text-muted);margin:0 0 12px;padding-left:18px">
              <li>Target URL: <code>{{ baseUrl }}/api/v1/gitea-webhook/{{ createdWebhookToken || '&lt;token&gt;' }}</code></li>
              <li>Content type: <code>application/json</code></li>
              <li>Secret: <code>{{ createdWebhookSecret || '&lt;secret&gt;' }}</code> — required; unsigned requests are refused</li>
            </ul>

            <h4 style="margin:0 0 6px">GitHub</h4>
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 4px">
              In your repository go to <strong>Settings → Webhooks → Add webhook</strong> and set:
            </p>
            <ul style="font-size:13px;color:var(--color-text-muted);margin:0 0 4px;padding-left:18px">
              <li>Payload URL: <code>{{ baseUrl }}/api/v1/github-webhook/{{ createdWebhookToken || '&lt;token&gt;' }}</code></li>
              <li>Content type: <code>application/json</code></li>
              <li>Secret: <code>{{ createdWebhookSecret || '&lt;secret&gt;' }}</code> — required; unsigned requests are refused</li>
              <li>Events: <em>Push</em>, <em>Pull requests</em>, <em>Issues</em></li>
            </ul>
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 12px">
              Card refs in commit messages and PR/issue titles (e.g. <code>PRJ-42</code>) are automatically linked.
            </p>

            <h4 style="margin:0 0 6px">GitLab</h4>
            <p style="font-size:13px;color:var(--color-text-muted);margin:0 0 4px">
              In your repository go to <strong>Settings → Webhooks</strong> and set:
            </p>
            <ul style="font-size:13px;color:var(--color-text-muted);margin:0 0 4px;padding-left:18px">
              <li>URL: <code>{{ baseUrl }}/api/v1/gitlab-webhook/{{ createdWebhookToken || '&lt;token&gt;' }}</code></li>
              <li>Secret token: <code>{{ createdWebhookSecret || '&lt;secret&gt;' }}</code> — required</li>
              <li>Trigger: <em>Push events</em>, <em>Merge request events</em>, <em>Issues events</em></li>
            </ul>
          </div>

          <table class="data-table" style="margin-top:24px">
            <thead>
              <tr>
                <th>Name</th>
                <th>Type</th>
                <th>Token (hint)</th>
                <th>Created</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!webhooks.length">
                <td colspan="5" style="text-align:center;color:var(--color-text-muted)">No webhooks yet</td>
              </tr>
              <tr v-for="wh in webhooks" :key="wh.id">
                <td>{{ wh.name }}</td>
                <td><span class="webhook-type-badge" :class="wh.type">{{ { gitea: 'Gitea/Forgejo', github: 'GitHub', gitlab: 'GitLab' }[wh.type] || 'Generic' }}</span></td>
                <td><code>…{{ wh.token_hint }}</code></td>
                <td>{{ formatDateTime(wh.created_at) }}</td>
                <td style="display:flex;gap:6px">
                  <button class="btn btn-secondary btn-sm" @click="regenerateWebhook(wh)">Regenerate</button>
                  <button class="btn btn-danger btn-sm" @click="deleteWebhook(wh)">Delete</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Deleted Cards Tab -->
        <div v-show="tab === 'deletedcards'" class="tab-content" role="tabpanel" id="tab-panel-deletedcards" aria-labelledby="tab-btn-deletedcards" data-help-context="projectSettings.deletedCards">
          <p style="font-size:13px;color:var(--color-text-muted);margin-bottom:16px">
            Permanently delete cards that were previously soft-deleted from the board.
          </p>
          <div v-if="loadingDeletedCards" style="color:var(--color-text-muted);font-size:13px">Loading…</div>
          <table v-else class="data-table">
            <thead>
              <tr>
                <th>Card</th>
                <th>Title</th>
                <th>Column</th>
                <th>Deleted</th>
                <th>By</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="deletedCards.length === 0">
                <td colspan="6" style="text-align:center;color:var(--color-text-muted)">No deleted cards.</td>
              </tr>
              <tr v-for="c in deletedCards" :key="c.id">
                <td><a href="#" class="card-link" @click.prevent="openDeletedCard(c)"><code>{{ project?.key_prefix }}-{{ c.card_number }}</code></a></td>
                <td><a href="#" class="card-link" @click.prevent="openDeletedCard(c)">{{ c.title }}</a></td>
                <td>{{ c.column_name }}</td>
                <td>{{ formatDateTime(c.deleted_at) }}</td>
                <td>{{ c.created_by }}</td>
                <td>
                  <button class="btn btn-danger btn-sm" @click="permanentDeleteCard(c)" :aria-label="'Permanently delete card ' + c.card_number">Delete forever</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Labels Tab -->
        <div v-show="tab === 'labels'" class="tab-content" role="tabpanel" id="tab-panel-labels" aria-labelledby="tab-btn-labels" data-help-context="projectSettings.labels">
          <div class="section-action">
            <button class="btn btn-primary btn-sm" @click="showAddLabel = true">+ Add Label</button>
          </div>
          <div class="labels-list">
            <div v-for="label in labels" :key="label.id" class="label-row">
              <span class="label-preview" :style="{ background: label.color }">{{ label.name }}</span>
              <button class="btn btn-secondary btn-sm" @click="openEditLabel(label)" :aria-label="`Edit label ${label.name}`">Edit</button>
              <button class="btn btn-danger btn-sm" @click="deleteLabel(label)">{{ $t('common.delete') }}</button>
            </div>
          </div>
        </div>
      </div>
  </main>

  <BaseModal v-if="showInvite" :title="$t('project.invite_member')" @close="showInvite = false" :resizable="true">
      <div class="form-group">
        <label class="form-label">{{ $t('project.select_user') }}</label>
        <div class="invite-search-wrap">
          <input class="form-input invite-search" v-model="inviteSearch" placeholder="Filter users…" />
        </div>
        <div class="invite-user-list">
          <label
            v-for="u in filteredInvitableUsers"
            :key="u.id"
            class="invite-user-row"
          >
            <input type="checkbox" :value="u.id" v-model="invite.userIds" class="invite-checkbox" />
            <div class="invite-avatar">
              <img v-if="getUserAvatar(u)" :src="getUserAvatar(u)" class="invite-avatar-img" />
              <template v-else>{{ getInitials(u) }}</template>
            </div>
            <span class="invite-name">{{ u.display_name || u.username }}</span>
            <span class="invite-email">{{ u.email }}</span>
          </label>
          <div v-if="!filteredInvitableUsers.length" class="invite-empty">No users available</div>
        </div>
        <div v-if="invite.userIds.length" class="invite-selected-count">
          {{ invite.userIds.length }} user{{ invite.userIds.length > 1 ? 's' : '' }} selected
        </div>
      </div>
      <div class="form-group">
        <label class="form-label">{{ $t('project.role') }}</label>
        <select class="form-input" v-model="invite.role">
          <option value="owner">{{ $t('project.roles.owner') }}</option>
          <option value="admin">{{ $t('project.roles.admin') }}</option>
          <option value="member">{{ $t('project.roles.member') }}</option>
          <option value="viewer">{{ $t('project.roles.viewer') }}</option>
        </select>
      </div>
      <template #footer>
        <button class="btn btn-secondary" @click="showInvite = false">{{ $t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="!invite.userIds.length" @click="sendInvite">{{ $t('project.invite_member') }}</button>
      </template>
  </BaseModal>

  <BaseModal v-if="showAddLabel || editingLabel" :title="editingLabel ? 'Edit Label' : 'Add Label'" @close="closeLabelModal" :resizable="true">
      <div class="form-group">
        <label class="form-label" for="field-label-name">Name</label>
        <input id="field-label-name" class="form-input" v-model="labelForm.name" autofocus />
      </div>
      <div class="form-group">
        <label class="form-label" for="field-label-color">{{ $t('project.color') }}</label>
        <input id="field-label-color" type="color" class="form-input" v-model="labelForm.color" :aria-label="$t('project.color')" style="height:40px;padding:4px;width:80px" />
      </div>
      <template #footer>
        <button class="btn btn-secondary" @click="closeLabelModal">{{ $t('common.cancel') }}</button>
        <button class="btn btn-primary" @click="saveLabel">{{ editingLabel ? $t('common.save') : $t('common.create') }}</button>
      </template>
  </BaseModal>

  <!-- Deleted card detail (read-only) -->
  <CardDetail
    v-if="selectedCard"
    :card="selectedCard"
    :labels="[]"
    :members="members"
    :project-slug="slug"
    :readonly="true"
    @close="selectedCard = null"
    @restore="selectedCard = null; loadDeletedCards()"
  />
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import BaseModal from '@/components/common/BaseModal.vue'
import CardDetail from '@/components/board/CardDetail.vue'
import { useProjectStore } from '@/stores/project'
import { useSidebarStore } from '@/stores/sidebar'
import { useUIStore } from '@/stores/ui'
import { useAuthStore } from '@/stores/auth'
import { projectsApi } from '@/api/projects'
import { groupsApi } from '@/api/groups'
import { authApi } from '@/api/auth'
import { useDateFormat } from '@/composables/useDateFormat'
import { useHelpSectionObserver } from '@/composables/useHelpSectionObserver'
import client from '@/api/client'
import { getServerUrl, resolveAssetUrl } from '@/api/serverConfig'
import { customersApi } from '@/api/customers'
import { useImageUpload } from '@/composables/useImageUpload'
import HelpIcon from '@/components/common/HelpIcon.vue'

const route = useRoute()
const { t } = useI18n()
const { formatDateTime } = useDateFormat()
const router = useRouter()
const slug = computed(() => route.params.slug)
const projectStore = useProjectStore()
const sidebarStore = useSidebarStore()
const ui = useUIStore()
const { uploadFromInput } = useImageUpload()
const auth = useAuthStore()

const tab = ref('general')

watch(tab, (activeTab) => {
  ui.setHelpContext(`projectSettings.${activeTab}`)
}, { immediate: true })

onBeforeUnmount(() => {
  ui.setHelpContext(null)
})

const settingsRootRef = ref(null)
useHelpSectionObserver(settingsRootRef)

const project = ref(null)
const members = ref([])
const projectGroups = ref([])
const allGroups = ref([])
let allGroupsLoaded = false
const addGroupId = ref('')
const addGroupRole = ref('member')
const labels = ref([])

const groupsNotOnProject = computed(() => {
  const assigned = new Set(projectGroups.value.map(g => g.group_id))
  return allGroups.value.filter(g => !assigned.has(g.id))
})
const showInvite = ref(false)
const showAddLabel = ref(false)
const editingLabel = ref(null)
const invite = ref({ userIds: [], role: 'member' })
const inviteSearch = ref('')
const allUsers = ref([])
const labelForm = ref({ name: '', color: '#6366f1' })
const form = ref({ name: '', description: '', color: '', avatar: '', customer_id: null, contract_id: null, board_type: 'kanban' })
const customers = ref([])
const allContracts = ref([])
const filteredContracts = computed(() =>
  allContracts.value.filter(c => c.customer_id === form.value.customer_id)
)

async function loadContractsForCustomer(customerId) {
  if (!customerId) { allContracts.value = []; return }
  try {
    const { data } = await customersApi.listContracts(customerId)
    allContracts.value = data || []
  } catch {}
}
const apiKeys = ref([])
const newKeyName = ref('')
const generatedKey = ref('')

// Webhooks state
const webhooks = ref([])
const newWebhookName = ref('')
const newWebhookType = ref('generic')
const createdWebhookToken = ref('')
const createdWebhookSecret = ref('')
const baseUrl = computed(() => getServerUrl() || window.location.origin)

function getUserAvatar(user) {
  if (!user) return null
  const url = user.avatar_url || user.gravatar_url || ''
  return resolveAssetUrl(url || '')
}

function getInitials(user) {
  return (user.display_name || user.username || '?').slice(0, 2).toUpperCase()
}

function getAvatarColor(user) {
  const colors = ["#6366f1", "#8b5cf6", "#ec4899", "#f59e0b", "#10b981", "#3b82f6", "#ef4444"]
  const charCode = (user?.username?.charCodeAt(0) || 0)
  return { background: colors[charCode % colors.length] }
}

// Users not yet in the project
const invitableUsers = computed(() => {
  const memberIds = new Set(members.value.map(m => m.user_id || m.user?.id))
  return allUsers.value.filter(u => !memberIds.has(u.id))
})

const filteredInvitableUsers = computed(() => {
  const q = inviteSearch.value.toLowerCase()
  if (!q) return invitableUsers.value
  return invitableUsers.value.filter(u =>
    (u.display_name || '').toLowerCase().includes(q) ||
    u.username.toLowerCase().includes(q) ||
    u.email.toLowerCase().includes(q)
  )
})

onMounted(async () => {
  const data = await projectStore.fetchProject(slug.value)
  project.value = data
  form.value = { name: data.name, description: data.description || '', color: data.color || '#6366f1', avatar: data.avatar || '', customer_id: data.customer_id || null, contract_id: data.contract_id || null, board_type: data.board_type || 'kanban' }
  loadMembers()
  loadLabels()
  // Load customers and contracts for the dropdowns
  try {
    const [custRes] = await Promise.all([customersApi.list()])
    customers.value = custRes.data || []
    // Fetch all contracts for the selected customer
    if (form.value.customer_id) {
      const conRes = await customersApi.listContracts(form.value.customer_id)
      allContracts.value = conRes.data || []
    }
  } catch {}
  // Load all active users for the invite dropdown
  try {
    const { data: users } = await client.get('/users')
    allUsers.value = users || []
  } catch {}
})

async function loadMembers() {
  const { data } = await projectsApi.listMembers(slug.value)
  members.value = data
  try {
    const { data: groups } = await groupsApi.listProjectGroups(slug.value)
    projectGroups.value = groups || []
  } catch {}
  if (auth.isAdmin && !allGroupsLoaded) {
    try {
      const { data: all } = await groupsApi.list()
      allGroups.value = all || []
      allGroupsLoaded = true
    } catch {}
  }
}

async function addGroupToProject() {
  if (!addGroupId.value) return
  try {
    await groupsApi.setProjectAccess(addGroupId.value, project.value.id, addGroupRole.value)
    const { data } = await groupsApi.listProjectGroups(slug.value)
    projectGroups.value = data || []
    addGroupId.value = ''
  } catch {
    ui.error('Failed to add group')
  }
}

async function removeGroupFromProject(groupId) {
  try {
    await groupsApi.removeProjectAccess(groupId, project.value.id)
    projectGroups.value = projectGroups.value.filter(g => g.group_id !== groupId)
  } catch {
    ui.error('Failed to remove group')
  }
}

async function loadLabels() {
  const { data } = await projectsApi.listLabels(slug.value)
  labels.value = data
}

async function saveGeneral() {
  if (!form.value.customer_id) {
    ui.error('A customer is required')
    return
  }
  try {
    await projectStore.updateProject(slug.value, form.value)
    ui.success('Saved')
  } catch (e) {
    ui.error(e.response?.data?.error || 'Failed')
  }
}

function onProjectAvatarSelected(e) {
  return uploadFromInput(e, (url) => {
    form.value.avatar = url
  }, 'Failed to upload avatar')
}

function groupAvatar(group) {
  return resolveAssetUrl(group?.avatar || '')
}

async function toggleClosed() {
  if (!project.value) return
  const isClosed = !project.value.is_closed
  try {
    const data = await projectStore.updateProject(slug.value, { is_closed: isClosed })
    project.value = data
    ui.success(isClosed ? t('board.board_closed') : t('board.reopen_board'))
    // Refresh sidebar so closed projects disappear / reappear
    sidebarStore.fetchAllProjects()
    sidebarStore.fetchStarred()
  } catch (e) {
    ui.error(e.response?.data?.error || 'Failed to update project')
  }
}

async function confirmDelete() {
  if (!await ui.confirm('Delete this project? This cannot be undone.', { destructive: true })) return
  try {
    await projectStore.deleteProject(slug.value)
    router.push('/')
  } catch (e) {
    ui.error('Failed to delete project')
  }
}

async function updateRole(member) {
  try {
    await projectsApi.updateMemberRole(slug.value, member.user.id, member.role)
  } catch (e) {
    ui.error('Failed to update role')
    loadMembers()
  }
}

async function removeMember(member) {
  if (!await ui.confirm('Remove this member?', { destructive: true })) return
  await projectsApi.removeMember(slug.value, member.user.id)
  loadMembers()
}

async function sendInvite() {
  if (!invite.value.userIds.length) return
  const users = allUsers.value.filter(u => invite.value.userIds.includes(u.id))
  let failed = 0
  for (const user of users) {
    try {
      await projectsApi.inviteMember(slug.value, { login: user.username, role: invite.value.role })
    } catch {
      failed++
    }
  }
  showInvite.value = false
  invite.value = { userIds: [], role: 'member' }
  inviteSearch.value = ''
  loadMembers()
  if (failed === 0) {
    ui.success(users.length > 1 ? `${users.length} members invited` : 'Member invited')
  } else {
    ui.error(`${failed} invitation(s) failed`)
  }
}

function openEditLabel(label) {
  editingLabel.value = label
  labelForm.value = { name: label.name, color: label.color }
}

function closeLabelModal() {
  showAddLabel.value = false
  editingLabel.value = null
  labelForm.value = { name: '', color: '#6366f1' }
}

async function saveLabel() {
  try {
    if (editingLabel.value) {
      await projectsApi.updateLabel(slug.value, editingLabel.value.id, labelForm.value)
    } else {
      await projectsApi.createLabel(slug.value, labelForm.value)
    }
    closeLabelModal()
    loadLabels()
  } catch (e) {
    ui.error(editingLabel.value ? 'Failed to update label' : 'Failed to create label')
  }
}

async function deleteLabel(label) {
  if (!await ui.confirm('Delete this label?', { destructive: true })) return
  await projectsApi.deleteLabel(slug.value, label.id)
  loadLabels()
}

async function loadApiKeys() {
  const { data } = await projectsApi.listApiKeys(slug.value)
  apiKeys.value = data
}

async function generateKey() {
  try {
    const { data } = await projectsApi.createApiKey(slug.value, newKeyName.value.trim())
    generatedKey.value = data.key
    newKeyName.value = ''
    loadApiKeys()
  } catch (e) {
    ui.error('Failed to generate key')
  }
}

async function revokeKey(key) {
  if (!await ui.confirm('Revoke this API key?', { destructive: true })) return
  await projectsApi.deleteApiKey(slug.value, key.id)
  loadApiKeys()
}

async function copyKey() {
  try {
    await navigator.clipboard.writeText(generatedKey.value)
    ui.success('Copied!')
  } catch {
    ui.error('Copy not available — select and copy the key manually')
  }
}

async function loadWebhooks() {
  try {
    const { data } = await projectsApi.listWebhooks(slug.value)
    webhooks.value = data
  } catch {}
}

async function createWebhook() {
  try {
    const { data } = await projectsApi.createWebhook(slug.value, {
      name: newWebhookName.value.trim(),
      type: newWebhookType.value,
    })
    createdWebhookToken.value = data.token
    createdWebhookSecret.value = data.secret || ''
    newWebhookName.value = ''
    newWebhookType.value = 'generic'
    await loadWebhooks()
  } catch (e) {
    ui.error(e.response?.data?.error || 'Failed to create webhook')
  }
}

async function deleteWebhook(wh) {
  if (!await ui.confirm('Delete this webhook?', { destructive: true })) return
  await projectsApi.deleteWebhook(slug.value, wh.id)
  await loadWebhooks()
}

async function regenerateWebhook(wh) {
  if (!await ui.confirm('Regenerate token? The old token will stop working immediately.', { destructive: true })) return
  try {
    const { data } = await projectsApi.regenerateWebhook(slug.value, wh.id)
    createdWebhookToken.value = data.token
    createdWebhookSecret.value = data.secret || ''
    await loadWebhooks()
  } catch (e) {
    ui.error('Failed to regenerate token')
  }
}

async function copyWebhookToken() {
  try {
    await navigator.clipboard.writeText(createdWebhookToken.value)
    ui.success('Copied!')
  } catch {
    ui.error('Copy not available — select and copy the token manually')
  }
}

async function copyWebhookSecret() {
  try {
    await navigator.clipboard.writeText(createdWebhookSecret.value)
    ui.success('Copied!')
  } catch {
    ui.error('Copy not available — select and copy the secret manually')
  }
}

// ── Deleted cards ──────────────────────────────────────────────────────────
const canManageDeletedCards = computed(() => {
  if (auth.isAdmin) return true
  const u = members.value.find(m => m.user?.id === auth.user?.id)
  return u && (u.role === 'admin' || u.role === 'owner')
})

const deletedCards = ref([])
const loadingDeletedCards = ref(false)
const selectedCard = ref(null)

async function openDeletedCard(card) {
  try {
    const { data } = await projectsApi.getCard(slug.value, card.id)
    selectedCard.value = data
  } catch {
    ui.error('Failed to load card')
  }
}

async function loadDeletedCards() {
  loadingDeletedCards.value = true
  try {
    const { data } = await projectsApi.listDeletedCards(slug.value)
    deletedCards.value = data || []
  } catch {
    ui.error('Failed to load deleted cards')
  } finally {
    loadingDeletedCards.value = false
  }
}

async function permanentDeleteCard(card) {
  if (!await ui.confirm(`Permanently delete ${project.value?.key_prefix}-${card.card_number} "${card.title}"? This cannot be undone.`, { destructive: true })) return
  try {
    await projectsApi.permanentDeleteCard(slug.value, card.id)
    deletedCards.value = deletedCards.value.filter(c => c.id !== card.id)
    ui.success('Card permanently deleted')
  } catch {
    ui.error('Failed to delete card')
  }
}
</script>

<style scoped>
.settings-main { flex: 1; padding: 32px 24px; }
.settings-container { max-width: 800px; margin: 0 auto; }
.settings-header { display: flex; align-items: center; gap: 16px; margin-bottom: 28px; }
.settings-header h1 { font-size: 22px; font-weight: 700; }

.settings-tabs { display: flex; gap: 0; border-bottom: 2px solid var(--color-border); margin-bottom: 28px; }
.tab { padding: 10px 20px; background: transparent; border: none; font-size: 14px; font-weight: 500; color: var(--color-text-muted); cursor: pointer; border-bottom: 2px solid transparent; margin-bottom: -2px; }
.tab.active { color: var(--color-primary); border-bottom-color: var(--color-primary); }
.tab:hover { color: var(--color-text); }

.tab-content { padding-top: 8px; }

.section-action { margin-bottom: 16px; }

.data-table { width: 100%; border-collapse: collapse; }
.data-table th, .data-table td { padding: 10px 12px; text-align: left; border-bottom: 1px solid var(--color-border); font-size: 13px; }
.data-table th { font-weight: 600; color: var(--color-text-muted); font-size: 12px; }
.data-table small { color: var(--color-text-muted); font-size: 11px; }

.labels-list { display: flex; flex-direction: column; gap: 8px; }
.label-row { display: flex; align-items: center; justify-content: space-between; padding: 8px 12px; background: #f8fafc; border-radius: var(--radius-sm); }
.label-preview { padding: 3px 10px; border-radius: 9999px; color: #fff; font-size: 12px; font-weight: 600; }

.danger-zone { margin-top: 40px; padding: 20px; border: 1px solid #fecaca; border-radius: var(--radius); background: #fff5f5; }
.danger-zone h3 { color: var(--color-danger); margin-bottom: 12px; font-size: 14px; }

.new-key-box { margin-top: 16px; padding: 16px; background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius); display: flex; flex-direction: column; gap: 8px; max-width: 560px; }
.new-key-notice { font-size: 13px; color: var(--color-text-muted); margin: 0; }
.new-key-value { font-size: 13px; word-break: break-all; background: var(--color-bg); padding: 8px; border-radius: var(--radius-sm); border: 1px solid var(--color-border); }

.api-docs { margin-top: 36px; padding: 20px; background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius); }
.api-docs h3 { font-size: 15px; font-weight: 700; margin-bottom: 16px; }
.api-docs p { font-size: 13px; margin-bottom: 12px; }
.api-endpoint { display: flex; align-items: center; gap: 10px; margin-bottom: 4px; }
.api-endpoint code { font-size: 13px; }
.endpoint-desc { font-size: 12px; color: var(--color-text-muted); }
.api-body { font-size: 12px; background: var(--color-bg); padding: 8px 12px; border-radius: var(--radius-sm); border: 1px solid var(--color-border); margin-bottom: 16px; }
.method { font-size: 11px; font-weight: 700; padding: 2px 6px; border-radius: 4px; color: #fff; }
.method.post { background: #10b981; }
.method.get { background: #3b82f6; }
.api-endpoint-gap { height: 12px; }

/* ── Invite multi-select ─────────────────────────────────── */
.invite-search-wrap { margin-bottom: 6px; }
.invite-search { width: 100%; }

.invite-user-list {
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  max-height: 220px;
  overflow-y: auto;
}

.invite-user-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  cursor: pointer;
  transition: background .1s;
  user-select: none;
}
.invite-user-row:not(:last-child) { border-bottom: 1px solid var(--color-border); }
.invite-user-row:hover { background: var(--color-bg); }

.invite-avatar {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--color-primary);
  color: #fff;
  font-size: 10px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  overflow: hidden;
}
.invite-avatar-img { width: 100%; height: 100%; object-fit: cover; }

.invite-checkbox { flex-shrink: 0; width: 15px; height: 15px; accent-color: var(--color-primary); cursor: pointer; } /* Kept checkbox styling */

.invite-name { font-size: 13px; font-weight: 500; flex: 1; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.invite-email { font-size: 11px; color: var(--color-text-muted); white-space: nowrap; }
.invite-empty { padding: 16px; text-align: center; color: var(--color-text-muted); font-size: 13px; }

.member-info-cell { display: flex; align-items: center; gap: 12px; }
.member-avatar-wrap { width: 32px; height: 32px; flex-shrink: 0; }
.member-avatar-img { width: 32px; height: 32px; border-radius: 50%; object-fit: cover; }
.member-avatar-initials { width: 32px; height: 32px; border-radius: 50%; display: flex; align-items: center; justify-content: center; color: #fff; font-size: 11px; font-weight: 600; }
.member-display-name { font-weight: 500; line-height: 1.2; }
.member-email-sub { color: var(--color-text-muted); font-size: 11px; }

.invite-selected-count {
  margin-top: 6px;
  font-size: 12px;
  color: var(--color-primary);
  font-weight: 500;
}
.method.patch { background: #f59e0b; }

.webhook-type-badge { font-size: 11px; font-weight: 600; padding: 2px 7px; border-radius: 9999px; }
.webhook-type-badge.gitea   { background: #dcfce7; color: #166534; }
.webhook-type-badge.github  { background: #f3f4f6; color: #111827; }
.webhook-type-badge.gitlab  { background: #fce7f3; color: #9d174d; }
.webhook-type-badge.generic { background: var(--color-surface); color: var(--color-text-muted); border: 1px solid var(--color-border); }

.webhook-docs { padding: 16px; background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius); max-width: 640px; }
.webhook-docs h4 { font-size: 13px; font-weight: 700; }

.form-hint { font-size: 12px; color: var(--color-text-muted); margin-top: 4px; }
.board-type-badge {
  display: inline-block;
  font-size: 10px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 9999px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.board-type-badge.scrum  { background: color-mix(in srgb, var(--color-primary) 15%, transparent); color: var(--color-primary); }
.board-type-badge.kanban { background: color-mix(in srgb, var(--color-success) 15%, transparent); color: var(--color-success); }
.project-avatar-preview {
  margin-top: 8px;
  width: 40px;
  height: 40px;
  border-radius: 8px;
  overflow: hidden;
  border: 1px solid var(--color-border);
}
.project-avatar-preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.group-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}
.group-avatar {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  object-fit: cover;
  border: 1px solid var(--color-border);
}
.card-link {
  color: var(--color-primary);
  text-decoration: none;
  cursor: pointer;
}
.card-link:hover {
  text-decoration: underline;
}
</style>
