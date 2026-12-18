package ws

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(userID uint, buf int) *Client {
	return &Client{userID: userID, send: make(chan []byte, buf)}
}

func hubFor(id uint) (*Hub, bool) {
	hubsMu.Lock()
	defer hubsMu.Unlock()
	h, ok := globalHubs[id]
	return h, ok
}

// Concurrent broadcasts, per-user sends and presence queries while slow
// clients are being dropped must neither race (go test -race) nor panic.
func TestHubConcurrentBroadcastsWithSlowClients(t *testing.T) {
	const id = 900001
	h := GetOrCreateHub(id)
	clients := make([]*Client, 0, 40)
	for i := 0; i < 40; i++ {
		c := newTestClient(uint(i%10), i%3) // buffers of 0, 1, 2: many become "slow"
		clients = append(clients, c)
		h.Register(c)
	}

	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for j := 0; j < 300; j++ {
				switch (w + j) % 4 {
				case 0:
					localBroadcastRaw(id, []byte(`{}`))
				case 1:
					BroadcastToUser(uint(j%10), Message{Type: "x"})
				case 2:
					IsUserOnline(uint(j % 10))
				case 3:
					clients[j%len(clients)].Send([]byte(`{}`))
				}
			}
		}(w)
	}
	wg.Wait()

	for _, c := range clients {
		c.hub.Unregister(c)
		c.Send([]byte(`{}`)) // after close: must be a no-op, not a panic
	}
	_, ok := hubFor(id)
	assert.False(t, ok, "empty hub is removed")
}

func TestHubSlowClientIsDroppedAndClosedOnce(t *testing.T) {
	const id = 900002
	h := GetOrCreateHub(id)
	slow := newTestClient(1, 0)
	fast := newTestClient(2, 16)
	h.Register(slow)
	h.Register(fast)

	localBroadcastRaw(id, []byte(`"m"`))

	h.mu.RLock()
	_, slowIn := h.clients[slow]
	_, fastIn := h.clients[fast]
	h.mu.RUnlock()
	assert.False(t, slowIn)
	assert.True(t, fastIn)
	_, open := <-slow.send
	assert.False(t, open, "slow client's channel is closed")

	// Its ReadPump still unregisters it later: no double close, and the
	// others hear that it left.
	h.Unregister(slow)
	h.Unregister(fast)
}

// A client registering on a hub that was removed in the meantime must land in
// the hub broadcasts reach.
func TestHubRegisterAfterRemoval(t *testing.T) {
	const id = 900003
	stale := GetOrCreateHub(id)
	first := newTestClient(1, 16)
	stale.Register(first)
	stale.Unregister(first) // hub empty -> removed
	_, ok := hubFor(id)
	require.False(t, ok)

	t.Run("no current hub: the stale one is re-added", func(t *testing.T) {
		c := newTestClient(2, 16)
		stale.Register(c)
		cur, ok := hubFor(id)
		require.True(t, ok)
		assert.Same(t, stale, cur)
		assert.Same(t, cur, c.hub)
		cur.Unregister(c)
	})

	t.Run("another hub took over: the client joins that one", func(t *testing.T) {
		fresh := GetOrCreateHub(id)
		other := newTestClient(3, 16)
		fresh.Register(other)
		require.NotSame(t, stale, fresh)

		c := newTestClient(4, 16)
		stale.Register(c)
		assert.Same(t, fresh, c.hub)

		drain(c)
		localBroadcastRaw(id, []byte(`"hello"`))
		assert.Equal(t, `"hello"`, string(<-c.send))
		fresh.Unregister(c)
		fresh.Unregister(other)
	})
}

func drain(c *Client) {
	for {
		select {
		case <-c.send:
		default:
			return
		}
	}
}
