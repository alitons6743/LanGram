package main

import (
	"net/http"
	"strings"
	"time"
)

type addGroupMemberRequest struct {
	VirtualID string `json:"virtual_id"`
}
type channelCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type channelResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	OwnerID      string    `json:"owner_id"`
	OwnerName    string    `json:"owner_name"`
	Subscribers  int       `json:"subscribers"`
	IsSubscribed bool      `json:"is_subscribed"`
	Role         string    `json:"role,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
type channelPostRequest struct {
	Body string `json:"body"`
}
type channelPostResponse struct {
	ID         string    `json:"id"`
	ChannelID  string    `json:"channel_id"`
	AuthorID   string    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

func (a *App) addChatMember(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID := r.PathValue("chatID")
	var req addGroupMemberRequest
	if !decode(w, r, &req) {
		return
	}
	req.VirtualID = strings.TrimSpace(req.VirtualID)
	var owner bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chats WHERE id=$1 AND created_by=$2 AND is_group=true)`, chatID, uid).Scan(&owner); err != nil || !owner {
		fail(w, 403, "forbidden", "Only the group creator can add members.")
		return
	}
	var memberID string
	if err := a.db.QueryRow(r.Context(), `SELECT id::text FROM users WHERE virtual_id=$1`, req.VirtualID).Scan(&memberID); err != nil {
		fail(w, 404, "user_not_found", "LanGram ID not found.")
		return
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO chat_members(chat_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, chatID, memberID)
	if err != nil {
		fail(w, 500, "server_error", "Could not add group member.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) removeChatMember(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID, vid := r.PathValue("chatID"), r.PathValue("virtualID")
	var owner bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chats WHERE id=$1 AND created_by=$2 AND is_group=true)`, chatID, uid).Scan(&owner); err != nil || !owner {
		fail(w, 403, "forbidden", "Only the group creator can remove members.")
		return
	}
	_, err := a.db.Exec(r.Context(), `DELETE FROM chat_members m USING users u WHERE m.user_id=u.id AND m.chat_id=$1 AND u.virtual_id=$2 AND m.user_id<>$3`, chatID, vid, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not remove member.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) listChannels(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT c.id::text,c.name,c.description,c.owner_id::text,u.display_name,
 (SELECT count(*) FROM channel_members cm WHERE cm.channel_id=c.id),
 EXISTS(SELECT 1 FROM channel_members cm WHERE cm.channel_id=c.id AND cm.user_id=$1),
 COALESCE((SELECT cm.role FROM channel_members cm WHERE cm.channel_id=c.id AND cm.user_id=$1),''),c.created_at
 FROM channels c JOIN users u ON u.id=c.owner_id ORDER BY c.created_at DESC LIMIT 200`, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not list channels.")
		return
	}
	defer rows.Close()
	out := []channelResponse{}
	for rows.Next() {
		var c channelResponse
		if rows.Scan(&c.ID, &c.Name, &c.Description, &c.OwnerID, &c.OwnerName, &c.Subscribers, &c.IsSubscribed, &c.Role, &c.CreatedAt) == nil {
			out = append(out, c)
		}
	}
	jsonOut(w, 200, map[string]any{"channels": out})
}
func (a *App) createChannel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	var req channelCreateRequest
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if len(req.Name) < 2 || len(req.Name) > 80 || len(req.Description) > 500 {
		fail(w, 400, "invalid_input", "Name must be 2–80 chars; description up to 500.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "server_error", "Could not create channel.")
		return
	}
	defer tx.Rollback(r.Context())
	var c channelResponse
	err = tx.QueryRow(r.Context(), `INSERT INTO channels(name,description,owner_id) VALUES($1,$2,$3) RETURNING id::text, name, description, owner_id::text, created_at`, req.Name, req.Description, uid).Scan(&c.ID, &c.Name, &c.Description, &c.OwnerID, &c.CreatedAt)
	if err != nil {
		fail(w, 409, "name_taken", "Channel name may already be in use.")
		return
	}
	c.OwnerName = ""
	c.Role = "owner"
	c.IsSubscribed = true
	c.Subscribers = 1
	_, err = tx.Exec(r.Context(), `INSERT INTO channel_members(channel_id,user_id,role) VALUES($1,$2,'owner')`, c.ID, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not initialize channel owner.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "server_error", "Could not commit channel.")
		return
	}
	jsonOut(w, 201, c)
}
func (a *App) subscribeChannel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	id := r.PathValue("channelID")
	tag, err := a.db.Exec(r.Context(), `INSERT INTO channel_members(channel_id,user_id,role) SELECT id,$2,'subscriber' FROM channels WHERE id=$1 ON CONFLICT DO NOTHING`, id, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not subscribe.")
		return
	}
	var exists bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM channels WHERE id=$1)`, id).Scan(&exists)
	if !exists {
		fail(w, 404, "not_found", "Channel not found.")
		return
	}
	_ = tag
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) unsubscribeChannel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	_, err := a.db.Exec(r.Context(), `DELETE FROM channel_members WHERE channel_id=$1 AND user_id=$2 AND role<>'owner'`, r.PathValue("channelID"), uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not unsubscribe.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) listChannelPosts(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	id := r.PathValue("channelID")
	var joined bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM channel_members WHERE channel_id=$1 AND user_id=$2)`, id, uid).Scan(&joined); err != nil || !joined {
		fail(w, 403, "forbidden", "Subscribe to this channel to view posts.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id::text,p.channel_id::text,p.author_id::text,u.display_name,p.body,p.created_at FROM channel_posts p JOIN users u ON u.id=p.author_id WHERE p.channel_id=$1 ORDER BY p.created_at DESC LIMIT 100`, id)
	if err != nil {
		fail(w, 500, "server_error", "Could not load posts.")
		return
	}
	defer rows.Close()
	out := []channelPostResponse{}
	for rows.Next() {
		var p channelPostResponse
		if rows.Scan(&p.ID, &p.ChannelID, &p.AuthorID, &p.AuthorName, &p.Body, &p.CreatedAt) == nil {
			out = append(out, p)
		}
	}
	jsonOut(w, 200, map[string]any{"posts": out})
}
func (a *App) createChannelPost(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	id := r.PathValue("channelID")
	var role string
	if err := a.db.QueryRow(r.Context(), `SELECT role FROM channel_members WHERE channel_id=$1 AND user_id=$2`, id, uid).Scan(&role); err != nil {
		fail(w, 403, "forbidden", "Subscribe to channel first.")
		return
	}
	if role != "owner" && role != "admin" {
		fail(w, 403, "forbidden", "Only channel admins can publish.")
		return
	}
	var req channelPostRequest
	if !decode(w, r, &req) {
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len(req.Body) > 4000 {
		fail(w, 400, "invalid_input", "Post must be 1–4000 characters.")
		return
	}
	var p channelPostResponse
	err := a.db.QueryRow(r.Context(), `INSERT INTO channel_posts(channel_id,author_id,body) VALUES($1,$2,$3) RETURNING id::text,channel_id::text,author_id::text,body,created_at`, id, uid, req.Body).Scan(&p.ID, &p.ChannelID, &p.AuthorID, &p.Body, &p.CreatedAt)
	if err != nil {
		fail(w, 500, "server_error", "Could not publish post.")
		return
	}
	_ = a.db.QueryRow(r.Context(), `SELECT display_name FROM users WHERE id=$1`, uid).Scan(&p.AuthorName)
	jsonOut(w, 201, p)
}
