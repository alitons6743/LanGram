package main

import (
	"context"
	"log"
	"net/http"
	"strings"

	"firebase.google.com/go/v4/messaging"
)

type fcmTokenRequest struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
}

func (a *App) registerFCM(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	var req fcmTokenRequest
	if !decode(w, r, &req) {
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if len(req.Token) < 40 || len(req.Token) > 4096 {
		fail(w, 400, "invalid_token", "Invalid FCM token.")
		return
	}
	if req.Platform == "" {
		req.Platform = "android"
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO device_tokens(user_id,token,platform) VALUES($1,$2,$3)
	 ON CONFLICT(token) DO UPDATE SET user_id=EXCLUDED.user_id,platform=EXCLUDED.platform,updated_at=now()`, uid, req.Token, req.Platform)
	if err != nil {
		fail(w, 500, "server_error", "Could not register device.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) unregisterFCM(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	var req fcmTokenRequest
	if !decode(w, r, &req) {
		return
	}
	_, err := a.db.Exec(r.Context(), `DELETE FROM device_tokens WHERE user_id=$1 AND token=$2`, uid, strings.TrimSpace(req.Token))
	if err != nil {
		fail(w, 500, "server_error", "Could not remove device.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) markChatRead(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID := r.PathValue("chatID")
	var member bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_members WHERE chat_id=$1 AND user_id=$2)`, chatID, uid).Scan(&member); err != nil || !member {
		fail(w, 403, "forbidden", "Chat membership required.")
		return
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO chat_read_state(user_id,chat_id,last_read_at) VALUES($1,$2,now())
	 ON CONFLICT(user_id,chat_id) DO UPDATE SET last_read_at=now()`, uid, chatID)
	if err != nil {
		fail(w, 500, "server_error", "Could not update read state.")
		return
	}
	jsonOut(w, 200, map[string]bool{"ok": true})
}
func (a *App) sendPushToChatMembers(chatID, senderID, senderName, body string) {
	if a.fcm == nil {
		return
	}
	ctx := context.Background()
	rows, err := a.db.Query(ctx, `SELECT DISTINCT dt.token FROM device_tokens dt JOIN chat_members cm ON cm.user_id=dt.user_id
	 WHERE cm.chat_id=$1 AND cm.user_id<>$2`, chatID, senderID)
	if err != nil {
		log.Printf("FCM token query: %v", err)
		return
	}
	defer rows.Close()
	tokens := []string{}
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tokens = append(tokens, t)
		}
	}
	for _, token := range tokens {
		_, err := a.fcm.Send(ctx, &messaging.Message{Token: token,
			Notification: &messaging.Notification{Title: senderName, Body: body},
			Data:         map[string]string{"chat_id": chatID, "type": "message"},
			Android:      &messaging.AndroidConfig{Priority: "high", Notification: &messaging.AndroidNotification{ChannelID: "langram_messages"}}})
		if err != nil {
			log.Printf("FCM send failed: %v", err)
		}
	}
}

func (a *App) sendPushToChannel(channelID, authorID, channelName, body string) {
	if a.fcm == nil {
		return
	}
	ctx := context.Background()
	rows, err := a.db.Query(ctx, `SELECT dt.token FROM device_tokens dt JOIN channel_members cm ON cm.user_id=dt.user_id WHERE cm.channel_id=$1 AND cm.user_id<>$2`, channelID, authorID)
	if err != nil {
		log.Printf("channel FCM token query: %v", err)
		return
	}
	defer rows.Close()
	tokens := []string{}
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tokens = append(tokens, t)
		}
	}
	for _, token := range tokens {
		_, err := a.fcm.Send(ctx, &messaging.Message{Token: token, Notification: &messaging.Notification{Title: channelName, Body: body}, Data: map[string]string{"channel_id": channelID, "type": "channel_post"}, Android: &messaging.AndroidConfig{Priority: "high", Notification: &messaging.AndroidNotification{ChannelID: "langram_messages"}}})
		if err != nil {
			log.Printf("channel FCM send failed: %v", err)
		}
	}
}
