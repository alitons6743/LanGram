package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type chatHub struct {
	mu      sync.RWMutex
	clients map[string]map[*wsClient]bool
}
type wsClient struct {
	conn   *websocket.Conn
	chatID string
	userID string
	send   chan []byte
}

func newChatHub() *chatHub { return &chatHub{clients: make(map[string]map[*wsClient]bool)} }
func (h *chatHub) add(c *wsClient) {
	h.mu.Lock()
	if h.clients[c.chatID] == nil {
		h.clients[c.chatID] = make(map[*wsClient]bool)
	}
	h.clients[c.chatID][c] = true
	h.mu.Unlock()
}
func (h *chatHub) remove(c *wsClient) {
	h.mu.Lock()
	if set := h.clients[c.chatID]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.clients, c.chatID)
		}
	}
	close(c.send)
	h.mu.Unlock()
	_ = c.conn.Close()
}
func (h *chatHub) broadcast(chatID string, event any) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	h.mu.RLock()
	for c := range h.clients[chatID] {
		select {
		case c.send <- data:
		default:
		}
	}
	h.mu.RUnlock()
}

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize: 4096, WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		} // native clients
		u, err := url.Parse(origin)
		return err == nil && strings.EqualFold(u.Host, r.Host)
	},
}

func (a *App) websocketChat(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		http.Error(w, "Bearer token required", http.StatusUnauthorized)
		return
	}
	chatID := r.URL.Query().Get("chat_id")
	if chatID == "" {
		http.Error(w, "chat_id required", 400)
		return
	}
	var member bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_members WHERE chat_id=$1 AND user_id=$2)`, chatID, uid).Scan(&member); err != nil || !member {
		http.Error(w, "chat membership required", http.StatusForbidden)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &wsClient{conn: conn, chatID: chatID, userID: uid, send: make(chan []byte, 32)}
	a.hub.add(c)
	a.hub.broadcast(chatID, map[string]any{"type": "presence", "user_id": uid, "online": true})
	go c.writePump()
	c.readPump(a.hub)
}
func (c *wsClient) readPump(h *chatHub) {
	defer func() {
		h.remove(c)
		h.broadcast(c.chatID, map[string]any{"type": "presence", "user_id": c.userID, "online": false})
	}()
	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error { c.conn.SetReadDeadline(time.Now().Add(60 * time.Second)); return nil })
	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var event struct {
			Type   string `json:"type"`
			Typing bool   `json:"typing"`
		}
		if json.Unmarshal(payload, &event) == nil && event.Type == "typing" {
			h.broadcast(c.chatID, map[string]any{"type": "typing", "user_id": c.userID, "typing": event.Typing})
		}
	}
}
func (c *wsClient) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	defer c.conn.Close()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
