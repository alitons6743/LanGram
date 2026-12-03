package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type App struct {
	db             *pgxpool.Pool
	secret         []byte
	botToken       string
	botInternalKey string
	hub            *chatHub
	fcm            *messaging.Client
}

type createIDRequest struct {
	TelegramChatID int64 `json:"telegram_chat_id"`
}
type beginRequest struct {
	VirtualID   string `json:"virtual_id"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}
type confirmRequest struct {
	VirtualID string `json:"virtual_id"`
	Code      string `json:"code"`
}
type loginRequest struct {
	VirtualID string `json:"virtual_id"`
	Password  string `json:"password"`
}
type createChatRequest struct {
	Title            string   `json:"title"`
	MemberVirtualIDs []string `json:"member_virtual_ids"`
}
type sendMessageRequest struct {
	Body string `json:"body"`
}
type chatResponse struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	IsGroup     bool      `json:"is_group"`
	CreatedAt   time.Time `json:"created_at"`
	UnreadCount int       `json:"unread_count,omitempty"`
}
type messageResponse struct {
	ID         string         `json:"id"`
	ChatID     string         `json:"chat_id"`
	SenderID   string         `json:"sender_id"`
	SenderName string         `json:"sender_name"`
	Body       string         `json:"body"`
	CreatedAt  time.Time      `json:"created_at"`
	EditedAt   *time.Time     `json:"edited_at,omitempty"`
	Deleted    bool           `json:"deleted,omitempty"`
	Reactions  map[string]int `json:"reactions,omitempty"`
}

type userResponse struct {
	ID          string `json:"id"`
	VirtualID   string `json:"virtual_id"`
	DisplayName string `json:"display_name"`
}

var virtualIDPattern = regexp.MustCompile(`^LG-RU-[0-9]{4}-[0-9]{4}$`)

func main() {
	dsn, secret := os.Getenv("DATABASE_URL"), os.Getenv("TOKEN_SECRET")
	if dsn == "" || len(secret) < 32 {
		log.Fatal("DATABASE_URL and TOKEN_SECRET (32+ chars) are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	app := &App{db: db, secret: []byte(secret), botToken: os.Getenv("TELEGRAM_BOT_TOKEN"), botInternalKey: os.Getenv("BOT_INTERNAL_KEY"), hub: newChatHub()}
	if os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") != "" {
		firebaseApp, fErr := firebase.NewApp(ctx, nil)
		if fErr == nil {
			app.fcm, fErr = firebaseApp.Messaging(ctx)
		}
		if fErr != nil {
			log.Printf("FCM initialization failed; push disabled: %v", fErr)
		}
	} else {
		log.Printf("GOOGLE_APPLICATION_CREDENTIALS unset; FCM push disabled")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", app.health)
	mux.HandleFunc("POST /internal/registration/id", app.createVirtualID)
	mux.HandleFunc("POST /v1/auth/begin", app.beginRegistration)
	mux.HandleFunc("POST /v1/auth/confirm", app.confirmRegistration)
	mux.HandleFunc("POST /v1/auth/login", app.login)
	mux.HandleFunc("GET /v1/chats", app.listChats)
	mux.HandleFunc("POST /v1/chats", app.createChat)
	mux.HandleFunc("GET /v1/chats/{chatID}/messages", app.listMessages)
	mux.HandleFunc("POST /v1/chats/{chatID}/messages", app.sendMessage)
	mux.HandleFunc("PATCH /v1/chats/{chatID}/messages/{messageID}", app.editMessage)
	mux.HandleFunc("DELETE /v1/chats/{chatID}/messages/{messageID}", app.deleteMessage)
	mux.HandleFunc("POST /v1/chats/{chatID}/messages/{messageID}/reactions", app.toggleMessageReaction)
	mux.HandleFunc("GET /v1/ws", app.websocketChat)
	mux.HandleFunc("PUT /v1/devices/fcm", app.registerFCM)
	mux.HandleFunc("DELETE /v1/devices/fcm", app.unregisterFCM)
	mux.HandleFunc("POST /v1/chats/{chatID}/read", app.markChatRead)
	mux.HandleFunc("POST /v1/chats/{chatID}/members", app.addChatMember)
	mux.HandleFunc("DELETE /v1/chats/{chatID}/members/{virtualID}", app.removeChatMember)
	mux.HandleFunc("GET /v1/channels", app.listChannels)
	mux.HandleFunc("POST /v1/channels", app.createChannel)
	mux.HandleFunc("POST /v1/channels/{channelID}/subscribe", app.subscribeChannel)
	mux.HandleFunc("DELETE /v1/channels/{channelID}/subscribe", app.unsubscribeChannel)
	mux.HandleFunc("GET /v1/channels/{channelID}/posts", app.listChannelPosts)
	mux.HandleFunc("POST /v1/channels/{channelID}/posts", app.createChannelPost)
	mux.HandleFunc("GET /v1/nfts", app.listNFTs)
	mux.HandleFunc("POST /v1/nfts", app.createNFT)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{Addr: ":" + port, Handler: headers(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("LanGram API listening on :%s", port)
	log.Fatal(srv.ListenAndServe())
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	jsonOut(w, 200, map[string]string{"status": "ok", "service": "langram-api"})
}

// Called only by the trusted LanGram bot service. The value is an app-only ID,
// deliberately not a telephone number and cannot receive calls or SMS.
func (a *App) createVirtualID(w http.ResponseWriter, r *http.Request) {
	var req createIDRequest
	if a.botInternalKey == "" || !hmac.Equal([]byte(r.Header.Get("X-Internal-Key")), []byte(a.botInternalKey)) {
		fail(w, http.StatusUnauthorized, "unauthorized", "Bot service authentication required.")
		return
	}
	if !decode(w, r, &req) || req.TelegramChatID == 0 {
		fail(w, 400, "invalid_input", "Telegram chat ID is required.")
		return
	}
	id, err := newVirtualID()
	if err != nil {
		fail(w, 500, "server_error", "Could not create ID.")
		return
	}
	_, err = a.db.Exec(r.Context(), `INSERT INTO registration_sessions(virtual_id,telegram_chat_id,expires_at) VALUES($1,$2,NOW()+INTERVAL '30 minutes')`, id, req.TelegramChatID)
	if err != nil {
		fail(w, 500, "server_error", "Could not create ID.")
		return
	}
	jsonOut(w, 201, map[string]string{"virtual_id": id, "note": "This is an app-only identifier, not a phone number."})
}

func (a *App) beginRegistration(w http.ResponseWriter, r *http.Request) {
	var req beginRequest
	if !decode(w, r, &req) {
		return
	}
	req.VirtualID = strings.TrimSpace(req.VirtualID)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if !virtualIDPattern.MatchString(req.VirtualID) || req.DisplayName == "" || len(req.DisplayName) > 64 || len(req.Password) < 10 || len(req.Password) > 72 {
		fail(w, 400, "invalid_input", "Check your LanGram ID, display name and password (10–72 characters).")
		return
	}
	var chatID int64
	err := a.db.QueryRow(r.Context(), `SELECT telegram_chat_id FROM registration_sessions WHERE virtual_id=$1 AND verified_at IS NULL AND expires_at>NOW()`, req.VirtualID).Scan(&chatID)
	if err != nil {
		fail(w, 404, "registration_not_found", "LanGram ID was not found or has expired. Get a new ID from the bot.")
		return
	}
	code, err := newCode()
	if err != nil {
		fail(w, 500, "server_error", "Could not create verification code.")
		return
	}
	codeHash := hash(code, a.secret)
	passHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, 500, "server_error", "Could not prepare account.")
		return
	}
	_, err = a.db.Exec(r.Context(), `UPDATE registration_sessions SET verification_code_hash=$1,display_name=$2,password_hash=$3,expires_at=NOW()+INTERVAL '5 minutes' WHERE virtual_id=$4`, codeHash, req.DisplayName, string(passHash), req.VirtualID)
	if err != nil {
		fail(w, 500, "server_error", "Could not start registration.")
		return
	}
	if err = a.sendTelegram(chatID, "Your LanGram verification code is: "+code+"\\nIt expires in 5 minutes. Never share this code."); err != nil {
		fail(w, 502, "telegram_delivery_failed", "Could not deliver the code. Check bot configuration and try again.")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "code_sent", "message": "A verification code was sent to your LanGram Telegram bot."})
}

func (a *App) confirmRegistration(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if !decode(w, r, &req) {
		return
	}
	if !virtualIDPattern.MatchString(req.VirtualID) || len(req.Code) != 6 {
		fail(w, 400, "invalid_input", "LanGram ID or code is invalid.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "server_error", "Could not confirm registration.")
		return
	}
	defer tx.Rollback(r.Context())
	var chatID int64
	var storedHash, displayName, passwordHash string
	err = tx.QueryRow(r.Context(), `SELECT telegram_chat_id,verification_code_hash,display_name,password_hash FROM registration_sessions WHERE virtual_id=$1 AND verified_at IS NULL AND expires_at>NOW() FOR UPDATE`, req.VirtualID).Scan(&chatID, &storedHash, &displayName, &passwordHash)
	if err != nil || !hmac.Equal([]byte(storedHash), []byte(hash(req.Code, a.secret))) {
		fail(w, 401, "invalid_code", "Code is incorrect or expired.")
		return
	}
	var user userResponse
	err = tx.QueryRow(r.Context(), `INSERT INTO users(username,password_hash,display_name,virtual_id,telegram_chat_id) VALUES($1,$2,$3,$4,$5) RETURNING id::text,virtual_id,display_name`, strings.ToLower(strings.ReplaceAll(req.VirtualID, "-", "_")), passwordHash, displayName, req.VirtualID, chatID).Scan(&user.ID, &user.VirtualID, &user.DisplayName)
	if err != nil {
		fail(w, 409, "account_exists", "This LanGram ID is already registered.")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE registration_sessions SET verified_at=NOW(),verification_code_hash=NULL,password_hash=NULL WHERE virtual_id=$1`, req.VirtualID)
	if err != nil {
		fail(w, 500, "server_error", "Could not complete registration.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "server_error", "Could not complete registration.")
		return
	}
	token, err := a.token(user.ID)
	if err != nil {
		fail(w, 500, "server_error", "Could not create session.")
		return
	}
	jsonOut(w, 201, map[string]any{"user": user, "token": token})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decode(w, r, &req) {
		return
	}
	var user userResponse
	var passHash string
	err := a.db.QueryRow(r.Context(), `SELECT id::text,virtual_id,display_name,password_hash FROM users WHERE virtual_id=$1`, req.VirtualID).Scan(&user.ID, &user.VirtualID, &user.DisplayName, &passHash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passHash), []byte(req.Password)) != nil {
		fail(w, 401, "invalid_credentials", "LanGram ID or password is incorrect.")
		return
	}
	token, err := a.token(user.ID)
	if err != nil {
		fail(w, 500, "server_error", "Could not create session.")
		return
	}
	jsonOut(w, 200, map[string]any{"user": user, "token": token})
}

// Auth tokens are HMAC signed payloads issued by token(). Authenticate and extract user UUID.
func (a *App) authenticatedUser(r *http.Request) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")), ".", 2)
	if len(parts) != 2 {
		return "", false
	}
	raw, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	sig, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write(raw)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return "", false
	}
	fields := strings.Split(string(raw), "|")
	if len(fields) != 2 {
		return "", false
	}
	exp, err := time.Parse(time.RFC3339, fields[1])
	if err != nil || time.Now().After(exp) {
		return "", false
	}
	return fields[0], true
}
func (a *App) listChats(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT c.id::text,COALESCE(c.title,''),c.is_group,c.created_at,
      (SELECT COUNT(*) FROM messages msg WHERE msg.chat_id=c.id AND msg.sender_id<>$1
       AND msg.created_at>COALESCE((SELECT rs.last_read_at FROM chat_read_state rs WHERE rs.chat_id=c.id AND rs.user_id=$1),TIMESTAMPTZ 'epoch'))
      FROM chats c JOIN chat_members m ON m.chat_id=c.id WHERE m.user_id=$1
      ORDER BY c.created_at DESC`, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not load chats.")
		return
	}
	defer rows.Close()
	out := []chatResponse{}
	for rows.Next() {
		var c chatResponse
		if rows.Scan(&c.ID, &c.Title, &c.IsGroup, &c.CreatedAt, &c.UnreadCount) == nil {
			out = append(out, c)
		}
	}
	jsonOut(w, 200, map[string]any{"chats": out})
}
func (a *App) createChat(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	var req createChatRequest
	if !decode(w, r, &req) {
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if len(req.MemberVirtualIDs) < 1 || len(req.MemberVirtualIDs) > 49 {
		fail(w, 400, "invalid_input", "Add 1–49 other members.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 500, "server_error", "Could not create chat.")
		return
	}
	defer tx.Rollback(r.Context())
	group := len(req.MemberVirtualIDs) > 1 || req.Title != ""
	title := req.Title
	if !group {
		_ = tx.QueryRow(r.Context(), `SELECT display_name FROM users WHERE virtual_id=$1`, req.MemberVirtualIDs[0]).Scan(&title)
	}
	var chatID string
	err = tx.QueryRow(r.Context(), `INSERT INTO chats(title,is_group,created_by) VALUES(NULLIF($1,''),$2,$3) RETURNING id::text`, title, group, uid).Scan(&chatID)
	if err != nil {
		fail(w, 500, "server_error", "Could not create chat.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO chat_members(chat_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, chatID, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not add creator.")
		return
	}
	for _, vid := range req.MemberVirtualIDs {
		var memberID string
		err = tx.QueryRow(r.Context(), `SELECT id::text FROM users WHERE virtual_id=$1`, strings.TrimSpace(vid)).Scan(&memberID)
		if err != nil {
			fail(w, 404, "user_not_found", "A requested LanGram user was not found.")
			return
		}
		if memberID == uid {
			continue
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO chat_members(chat_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, chatID, memberID)
		if err != nil {
			fail(w, 500, "server_error", "Could not add member.")
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		fail(w, 500, "server_error", "Could not commit chat.")
		return
	}
	jsonOut(w, 201, map[string]string{"chat_id": chatID, "title": title})
}
func (a *App) listMessages(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID := r.PathValue("chatID")
	var member bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_members WHERE chat_id=$1 AND user_id=$2)`, chatID, uid).Scan(&member); err != nil || !member {
		fail(w, 403, "forbidden", "You are not a member of this chat.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT m.id::text,m.chat_id::text,m.sender_id::text,u.display_name,
      CASE WHEN m.deleted_at IS NOT NULL THEN 'Сообщение удалено' ELSE m.body END,m.created_at,m.edited_at,(m.deleted_at IS NOT NULL),
      COALESCE((SELECT jsonb_object_agg(emoji,cnt)::text FROM (SELECT emoji,count(*)::int cnt FROM message_reactions mr WHERE mr.message_id=m.id GROUP BY emoji) rx),'{}')
      FROM messages m JOIN users u ON u.id=m.sender_id WHERE m.chat_id=$1 ORDER BY m.created_at DESC LIMIT 100`, chatID)
	if err != nil {
		fail(w, 500, "server_error", "Could not load messages.")
		return
	}
	defer rows.Close()
	out := []messageResponse{}
	for rows.Next() {
		var m messageResponse
		if func() error {
			var reactions string
			err := rows.Scan(&m.ID, &m.ChatID, &m.SenderID, &m.SenderName, &m.Body, &m.CreatedAt, &m.EditedAt, &m.Deleted, &reactions)
			if err == nil {
				_ = json.Unmarshal([]byte(reactions), &m.Reactions)
			}
			return err
		}() == nil {
			out = append(out, m)
		}
	}
	jsonOut(w, 200, map[string]any{"messages": out})
}
func (a *App) sendMessage(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	chatID := r.PathValue("chatID")
	var req sendMessageRequest
	if !decode(w, r, &req) {
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len(req.Body) > 4000 {
		fail(w, 400, "invalid_input", "Message must contain 1–4000 characters.")
		return
	}
	var member bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_members WHERE chat_id=$1 AND user_id=$2)`, chatID, uid).Scan(&member)
	if !member {
		fail(w, 403, "forbidden", "You are not a member of this chat.")
		return
	}
	var m messageResponse
	err := a.db.QueryRow(r.Context(), `INSERT INTO messages(chat_id,sender_id,body) VALUES($1,$2,$3)
      RETURNING id::text,chat_id::text,sender_id::text,body,created_at`, chatID, uid, req.Body).Scan(&m.ID, &m.ChatID, &m.SenderID, &m.Body, &m.CreatedAt)
	if err != nil {
		fail(w, 500, "server_error", "Could not send message.")
		return
	}
	_ = a.db.QueryRow(r.Context(), `SELECT display_name FROM users WHERE id=$1`, uid).Scan(&m.SenderName)
	a.hub.broadcast(m.ChatID, map[string]any{"type": "message", "message": m})
	go a.sendPushToChatMembers(m.ChatID, uid, m.SenderName, m.Body)
	jsonOut(w, 201, m)
}

func (a *App) sendTelegram(chatID int64, message string) error {
	if a.botToken == "" {
		return fmt.Errorf("TELEGRAM_BOT_TOKEN is not configured")
	}
	body, _ := json.Marshal(map[string]any{"chat_id": chatID, "text": message})
	req, err := http.NewRequest(http.MethodPost, "https://api.telegram.org/bot"+a.botToken+"/sendMessage", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("telegram returned %s", resp.Status)
	}
	return nil
}
func (a *App) token(userID string) (string, error) {
	payload := userID + "|" + time.Now().Add(24*time.Hour).UTC().Format(time.RFC3339)
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(mac.Sum(nil)), nil
}
func newVirtualID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("LG-RU-%04d-%04d", (int(b[0])<<8|int(b[1]))%10000, (int(b[2])<<8|int(b[3]))%10000), nil
}
func newCode() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	n := (int(b[0])<<16 | int(b[1])<<8 | int(b[2])) % 1000000
	return fmt.Sprintf("%06d", n), nil
}
func hash(value string, secret []byte) string {
	m := hmac.New(sha256.New, secret)
	_, _ = m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		fail(w, 400, "invalid_json", "Request body is invalid.")
		return false
	}
	return true
}
func fail(w http.ResponseWriter, status int, code, message string) {
	jsonOut(w, status, map[string]string{"error": code, "message": message})
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
