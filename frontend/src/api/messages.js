import client from './client'

export const messagesApi = {
  // Legacy 1-on-1 direct messages (kept for backward compatibility)
  listConversations: () => client.get('/direct-messages/conversations'),
  listUsers: () => client.get('/users'),
  listMessages: (userId) => client.get(`/direct-messages/${userId}`),
  sendMessage: (userId, data) => client.post(`/direct-messages/${userId}`, data),
  deleteMessage: (userId, msgId) => client.delete(`/direct-messages/${userId}/${msgId}`),

  // Conversations API (1-on-1 and group)
  getConversations: () => client.get('/conversations'),
  createConversation: (data) => client.post('/conversations', data),
  getMessages: (convId) => client.get(`/conversations/${convId}/messages`),
  sendConvMessage: (convId, data) => client.post(`/conversations/${convId}/messages`, data),
  deleteConvMessage: (convId, msgId) => client.delete(`/conversations/${convId}/messages/${msgId}`),
  leaveConversation: (convId) => client.delete(`/conversations/${convId}`),
  addMember: (convId, data) => client.post(`/conversations/${convId}/members`, data),
  removeMember: (convId, userId) => client.delete(`/conversations/${convId}/members/${userId}`),
  uploadAvatar: (convId, formData) => client.post(`/conversations/${convId}/avatar`, formData),
  editConvMessage: (convId, msgId, body) => client.patch(`/conversations/${convId}/messages/${msgId}`, { body }),
  toggleConvReaction: (convId, msgId, emoji) => client.post(`/conversations/${convId}/messages/${msgId}/reactions`, { emoji }),
  /** LiveKit room token for group video (503 if not configured on server). */
  getLiveKitToken: (convId) => client.get(`/conversations/${convId}/livekit-token`),
  /** Create a call guest link (the plaintext URL is only returned here). */
  createGuestLink: (convId, expiresInHours = 24, allowChat = false) =>
    client.post(`/conversations/${convId}/guest-links`, { expires_in_hours: expiresInHours, allow_chat: allowChat }),
}

/** Public endpoints behind a call guest link — no account needed. */
export const guestCallApi = {
  info: (token) => client.get(`/guest/call/${token}`),
  join: (token, name) => client.post(`/guest/call/${token}/join`, { name }),
}
