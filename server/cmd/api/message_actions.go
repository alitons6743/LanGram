package main

import (
	"net/http"
	"strings"
)

type editMessageRequest struct {
	Body string `json:"body"`
}
type reactionRequest struct {
	Emoji string `json:"emoji"`
}

func (a *App) editMessage(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID, messageID := r.PathValue("chatID"), r.PathValue("messageID")
	var req editMessageRequest
	if !decode(w, r, &req) {
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len(req.Body) > 4000 {
		fail(w, 400, "invalid_input", "Message must contain 1–4000 characters.")
		return
	}
	var m messageResponse
	err := a.db.QueryRow(r.Context(), `UPDATE messages SET body=$1,edited_at=now() WHERE id=$2 AND chat_id=$3 AND sender_id=$4 AND deleted_at IS NULL RETURNING id::text,chat_id::text,sender_id::text,body,created_at,edited_at`, req.Body, messageID, chatID, uid).Scan(&m.ID, &m.ChatID, &m.SenderID, &m.Body, &m.CreatedAt, &m.EditedAt)
	if err != nil {
		fail(w, 404, "not_found", "Message not found or you are not its author.")
		return
	}
	_ = a.db.QueryRow(r.Context(), `SELECT display_name FROM users WHERE id=$1`, uid).Scan(&m.SenderName)
	a.hub.broadcast(chatID, map[string]any{"type": "message", "message": m})
	jsonOut(w, 200, m)
}
func (a *App) deleteMessage(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID, messageID := r.PathValue("chatID"), r.PathValue("messageID")
	var m messageResponse
	err := a.db.QueryRow(r.Context(), `UPDATE messages SET body='Сообщение удалено',deleted_at=now() WHERE id=$1 AND chat_id=$2 AND sender_id=$3 AND deleted_at IS NULL RETURNING id::text,chat_id::text,sender_id::text,body,created_at`, messageID, chatID, uid).Scan(&m.ID, &m.ChatID, &m.SenderID, &m.Body, &m.CreatedAt)
	if err != nil {
		fail(w, 404, "not_found", "Message not found or you are not its author.")
		return
	}
	m.Deleted = true
	_ = a.db.QueryRow(r.Context(), `SELECT display_name FROM users WHERE id=$1`, uid).Scan(&m.SenderName)
	a.hub.broadcast(chatID, map[string]any{"type": "message", "message": m})
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) toggleMessageReaction(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID, messageID := r.PathValue("chatID"), r.PathValue("messageID")
	var req reactionRequest
	if !decode(w, r, &req) {
		return
	}
	req.Emoji = strings.TrimSpace(req.Emoji)
	allowed := map[string]bool{"👍": true, "❤️": true, "😂": true, "🔥": true, "👏": true, "😮": true, "😢": true}
	if !allowed[req.Emoji] {
		fail(w, 400, "invalid_reaction", "Emoji not supported.")
		return
	}
	var member bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_members WHERE chat_id=$1 AND user_id=$2)`, chatID, uid).Scan(&member); err != nil || !member {
		fail(w, 403, "forbidden", "Chat membership required.")
		return
	}
	var belongs bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM messages WHERE id=$1 AND chat_id=$2 AND deleted_at IS NULL)`, messageID, chatID).Scan(&belongs)
	if !belongs {
		fail(w, 404, "not_found", "Message not found.")
		return
	}
	var exists bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM message_reactions WHERE message_id=$1 AND user_id=$2 AND emoji=$3)`, messageID, uid, req.Emoji).Scan(&exists)
	if exists {
		_, _ = a.db.Exec(r.Context(), `DELETE FROM message_reactions WHERE message_id=$1 AND user_id=$2 AND emoji=$3`, messageID, uid, req.Emoji)
	} else {
		_, err := a.db.Exec(r.Context(), `INSERT INTO message_reactions(message_id,user_id,emoji) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, messageID, uid, req.Emoji)
		if err != nil {
			fail(w, 500, "server_error", "Could not react.")
			return
		}
	}
	var count int
	_ = a.db.QueryRow(r.Context(), `SELECT count(*) FROM message_reactions WHERE message_id=$1 AND emoji=$2`, messageID, req.Emoji).Scan(&count)
	event := map[string]any{"type": "reaction", "message_id": messageID, "emoji": req.Emoji, "count": count, "user_id": uid, "active": !exists}
	a.hub.broadcast(chatID, event)
	jsonOut(w, 200, event)
}
