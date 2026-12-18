package ws

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 30 * time.Second
	maxMessageSize = 16384
)

type Client struct {
	hub         *Hub
	conn        *websocket.Conn
	send        chan []byte
	userID      uint
	username    string
	displayName string
	avatarURL   string
	projectID   uint
	projectName string
	projectSlug string
	globalRole  string

	// injected handler for incoming chat messages
	onMessage func(client *Client, raw []byte)

	// sendMu guards closed: send is closed exactly once, and never sent on
	// afterwards, however many goroutines (hub fan-out, BroadcastToUser, the
	// client's own ReadPump replies) race with the close.
	sendMu sync.Mutex
	closed bool
}

// trySend queues data without blocking. It reports false when the client is
// closed or its buffer is full.
func (c *Client) trySend(data []byte) bool {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

// close closes the send channel once; WritePump then ends the connection.
func (c *Client) close() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

func NewClient(hub *Hub, conn *websocket.Conn, userID uint, username, displayName, avatarURL string, projectID uint, projectName, projectSlug, globalRole string, onMessage func(*Client, []byte)) *Client {
	return &Client{
		hub:         hub,
		conn:        conn,
		send:        make(chan []byte, 256),
		userID:      userID,
		username:    username,
		displayName: displayName,
		avatarURL:   avatarURL,
		projectID:   projectID,
		projectName: projectName,
		projectSlug: projectSlug,
		globalRole:  globalRole,
		onMessage:   onMessage,
	}
}

func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure, websocket.CloseNoStatusReceived) {
				log.Printf("ws error: %v", err)
			}
			break
		}
		if c.onMessage != nil {
			c.onMessage(c, raw)
		}
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) UserID() uint        { return c.userID }
func (c *Client) ProjectID() uint     { return c.projectID }
func (c *Client) ProjectName() string { return c.projectName }
func (c *Client) ProjectSlug() string { return c.projectSlug }
func (c *Client) GlobalRole() string  { return c.globalRole }
func (c *Client) Username() string    { return c.username }
func (c *Client) DisplayName() string { return c.displayName }

func (c *Client) Send(data []byte) {
	c.trySend(data)
}

func (c *Client) SendError(code, message, id string) {
	msg := Message{
		Type:    TypeError,
		Payload: ErrorPayload{Code: code, Message: message, ID: id},
	}
	data, _ := json.Marshal(msg)
	c.trySend(data)
}
