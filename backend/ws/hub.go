package ws

import (
	"encoding/json"
	"sync"
)

// Hub maintains a set of clients for a project (or, for user hubs, one user)
// and broadcasts messages to them.
//
// There is deliberately no per-hub goroutine: registering, unregistering and
// broadcasting all happen directly under mu. Sends to clients never block
// (Client.trySend), so holding the lock while fanning out is cheap. An earlier
// design with a run() goroutine mutated the client map under a read lock
// (a fatal concurrent map access with BroadcastToUser), closed send channels
// that other goroutines were still sending on, leaked its goroutine when the
// hub was removed, could deadlock sending presence to its own channel, and
// could register a client in a hub that had just been removed.
type Hub struct {
	projectID uint
	clients   map[*Client]bool
	mu        sync.RWMutex
}

// GlobalHubs maps projectID -> Hub. Access must be guarded by hubsMu.
// Lock order: hubsMu before Hub.mu.
var (
	globalHubs = make(map[uint]*Hub)
	hubsMu     sync.Mutex
)

// GetOrCreateUserHub returns a dedicated notification hub for a specific user.
// The hub is stored in globalHubs under (userID | 0x80000000) to avoid
// collisions with real project IDs, and is found automatically by BroadcastToUser.
func GetOrCreateUserHub(userID uint) *Hub {
	return GetOrCreateHub(userID | 0x80000000)
}

// GetOrCreateHub returns the hub for a project, creating it if needed.
func GetOrCreateHub(projectID uint) *Hub {
	hubsMu.Lock()
	defer hubsMu.Unlock()

	if h, ok := globalHubs[projectID]; ok {
		return h
	}
	h := &Hub{
		projectID: projectID,
		clients:   make(map[*Client]bool),
	}
	globalHubs[projectID] = h
	return h
}

// Register adds a client to the hub. If the hub was removed (emptied) between
// GetOrCreateHub and this call, the client joins the hub that is now current
// for the project instead — re-adding this one if there is none — so it never
// ends up in a hub that broadcasts cannot reach. Call before starting the
// client's pumps.
func (h *Hub) Register(client *Client) {
	hubsMu.Lock()
	target, ok := globalHubs[h.projectID]
	if !ok {
		target = h
		globalHubs[h.projectID] = h
	}
	client.hub = target
	target.mu.Lock()
	target.clients[client] = true
	target.mu.Unlock()
	hubsMu.Unlock()

	target.sendPresenceList(client)
	target.broadcastPresence(client, true)
}

// Unregister removes a client, closes its send channel, tells the remaining
// clients the user left and removes the hub once it is empty.
func (h *Hub) Unregister(client *Client) {
	hubsMu.Lock()
	h.mu.Lock()
	delete(h.clients, client)
	if len(h.clients) == 0 && globalHubs[h.projectID] == h {
		delete(globalHubs, h.projectID)
	}
	h.mu.Unlock()
	hubsMu.Unlock()

	client.close()
	// Also when fanout already dropped the client as slow: the others still
	// have to learn that this user left.
	h.broadcastPresence(client, false)
}

// fanout delivers data to every client of the hub. A client whose buffer is
// full is dropped and its channel closed; its WritePump then closes the
// connection and its ReadPump unregisters it.
func (h *Hub) fanout(data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		if !client.trySend(data) {
			delete(h.clients, client)
			client.close()
		}
	}
}

func (h *Hub) broadcastPresence(client *Client, joined bool) {
	msgType := TypePresenceLeft
	var payload interface{}

	if joined {
		msgType = TypePresenceJoined
		payload = PresenceUser{
			ID:          client.userID,
			Username:    client.username,
			DisplayName: client.displayName,
			AvatarURL:   client.avatarURL,
		}
	} else {
		payload = map[string]uint{"user_id": client.userID}
	}

	msg := Message{Type: msgType, Payload: payload}
	data, _ := json.Marshal(msg)
	h.fanout(data)
}

func (h *Hub) sendPresenceList(target *Client) {
	h.mu.RLock()
	users := make([]PresenceUser, 0, len(h.clients))
	for c := range h.clients {
		users = append(users, PresenceUser{
			ID:          c.userID,
			Username:    c.username,
			DisplayName: c.displayName,
			AvatarURL:   c.avatarURL,
		})
	}
	h.mu.RUnlock()

	msg := Message{Type: TypePresenceList, Payload: map[string]interface{}{"users": users}}
	data, _ := json.Marshal(msg)
	target.trySend(data)
}

// BroadcastToProject sends a message to all clients of a project.
// In memory mode, delivery is direct. In Redis mode, the message is
// published to the shared channel and delivered via the subscriber.
func BroadcastToProject(projectID uint, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	if globalPubSub.IsLocal() {
		localBroadcastRaw(projectID, data)
		return
	}

	env, _ := json.Marshal(broadcastEnvelope{ProjectID: projectID, Data: json.RawMessage(data)})
	if err := globalPubSub.Publish(broadcastChannel, env); err != nil {
		// Fallback to local delivery if Redis is unavailable
		localBroadcastRaw(projectID, data)
	}
}

// localBroadcastRaw delivers a pre-serialised message to the local hub, if present.
func localBroadcastRaw(projectID uint, data []byte) {
	hubsMu.Lock()
	h, ok := globalHubs[projectID]
	hubsMu.Unlock()
	if ok {
		h.fanout(data)
	}
}

// BroadcastToUser sends a message to all WebSocket connections belonging to a specific user.
func BroadcastToUser(userID uint, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	hubsMu.Lock()
	hubs := make([]*Hub, 0, len(globalHubs))
	for _, h := range globalHubs {
		hubs = append(hubs, h)
	}
	hubsMu.Unlock()
	for _, h := range hubs {
		h.mu.RLock()
		for c := range h.clients {
			if c.userID == userID {
				c.trySend(data)
			}
		}
		h.mu.RUnlock()
	}
}

// IsUserOnline reports whether the user has at least one active WebSocket connection.
func IsUserOnline(userID uint) bool {
	hubsMu.Lock()
	hubs := make([]*Hub, 0, len(globalHubs))
	for _, h := range globalHubs {
		hubs = append(hubs, h)
	}
	hubsMu.Unlock()
	for _, h := range hubs {
		h.mu.RLock()
		for c := range h.clients {
			if c.userID == userID {
				h.mu.RUnlock()
				return true
			}
		}
		h.mu.RUnlock()
	}
	return false
}

// GetAllOnlineUsers returns a deduplicated list of all currently connected users across all hubs.
func GetAllOnlineUsers() []PresenceUser {
	hubsMu.Lock()
	hubs := make([]*Hub, 0, len(globalHubs))
	for _, h := range globalHubs {
		hubs = append(hubs, h)
	}
	hubsMu.Unlock()

	seen := make(map[uint]bool)
	var users []PresenceUser
	for _, h := range hubs {
		h.mu.RLock()
		for c := range h.clients {
			if !seen[c.userID] {
				seen[c.userID] = true
				users = append(users, PresenceUser{
					ID:          c.userID,
					Username:    c.username,
					DisplayName: c.displayName,
					AvatarURL:   c.avatarURL,
				})
			}
		}
		h.mu.RUnlock()
	}
	return users
}
