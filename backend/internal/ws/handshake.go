// Package ws — the upgrade and sign-in for both channels: accept the
// WebSocket, check capacity, read the first-frame JWT, check its account,
// then hand a Client to serve.
package ws

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/connections"
	"github.com/revtex/squelch/internal/db"
)

func wsAcceptOptions(r *http.Request) *websocket.AcceptOptions {
	patterns := []string{r.Host}

	// Allow localhost dev frontend origins (e.g. :5173) when backend runs on localhost.
	hostname := strings.ToLower(r.URL.Hostname())
	if hostname == "" {
		if u, err := url.Parse("http://" + r.Host); err == nil {
			hostname = strings.ToLower(u.Hostname())
		}
	}
	if hostname == "localhost" || hostname == "127.0.0.1" {
		patterns = append(patterns,
			"localhost:*",
			"127.0.0.1:*",
		)
	}

	return &websocket.AcceptOptions{
		OriginPatterns: patterns,
		// Compression stays off deliberately. With permessage-deflate and
		// context takeover, every message after the first depends on the
		// LZ77 window left by the previous one. A client whose inflater
		// does not carry that window across messages completes the
		// handshake, decodes the first (self-contained) scanner.config
		// frame, then fails on the first call.new and drops the TCP
		// connection with no close frame — reconnecting in a ~4s loop, so
		// calls and the listener count never appear. iOS Safari hit
		// exactly this. Context takeover also split one 117 KB config
		// into 209 continuation frames. See the library's own note: it
		// defaults to disabled and warns about Safari.
		CompressionMode: websocket.CompressionDisabled,
	}
}

// HandleListenerWS upgrades the HTTP connection for a legacy (3-letter
// array-framed) listener WebSocket. Used on /ws and /api/ws.
func HandleListenerWS(hub *Hub, queries *db.Queries) http.HandlerFunc {
	return handleListenerWS(hub, queries, false)
}

// HandleListenerWSv1 upgrades the HTTP connection for a native (JSON-object
// framed) listener WebSocket. Used on /api/v1/ws/listener. The auth
// handshake is identical to the legacy path; only the per-client encoder
// differs (selected via Client.protocolVersion).
func HandleListenerWSv1(hub *Hub, queries *db.Queries) http.HandlerFunc {
	return handleListenerWS(hub, queries, true)
}

// HandleAdminWS upgrades the HTTP connection for a legacy admin WebSocket.
// Auth is performed via the first message (JWT token) after upgrade,
// matching the listener WS pattern — token never appears in the URL.
func HandleAdminWS(hub *Hub, queries *db.Queries) http.HandlerFunc {
	return handleAdminWS(hub, queries, false)
}

// HandleAdminWSv1 upgrades the HTTP connection for a native (JSON-object
// framed) admin WebSocket. Used on /api/v1/ws/admin.
func HandleAdminWSv1(hub *Hub, queries *db.Queries) http.HandlerFunc {
	return handleAdminWS(hub, queries, true)
}

// endpoint is one of the four upgrade routes.
type endpoint struct {
	hub     *Hub
	queries *db.Queries
	isV1    bool
	channel string // "listener" or "admin", for logs
}

// handshake is one upgraded connection that is not yet a Client.
type handshake struct {
	endpoint
	conn *websocket.Conn
	r    *http.Request
}

func handleListenerWS(hub *Hub, queries *db.Queries, isV1 bool) http.HandlerFunc {
	e := endpoint{hub: hub, queries: queries, isV1: isV1, channel: "listener"}
	return func(w http.ResponseWriter, r *http.Request) {
		if hs, ok := e.accept(w, r); ok {
			hs.listener(r.Context())
		}
	}
}

func handleAdminWS(hub *Hub, queries *db.Queries, isV1 bool) http.HandlerFunc {
	e := endpoint{hub: hub, queries: queries, isV1: isV1, channel: "admin"}
	return func(w http.ResponseWriter, r *http.Request) {
		if hs, ok := e.accept(w, r); ok {
			hs.admin(r.Context())
		}
	}
}

func (e endpoint) accept(w http.ResponseWriter, r *http.Request) (*handshake, bool) {
	conn, err := websocket.Accept(w, r, wsAcceptOptions(r))
	if err != nil {
		slog.Error("ws: failed to accept "+e.channel+" connection",
			"error", err,
			"origin", r.Header.Get("Origin"),
			"host", r.Host,
			"v1", e.isV1,
		)
		return nil, false
	}
	return &handshake{endpoint: e, conn: conn, r: r}, true
}

// listener runs a Listener connection: the server's capacity, then sign-in
// unless public access is on, then the user's own limit, the welcome and serve.
func (hs *handshake) listener(ctx context.Context) {
	slog.Debug("ws: listener connection accepted", "ip", connections.ClientFrom(ctx).IP, "peer", hs.r.RemoteAddr, "v1", hs.isV1)
	if hs.serverFull(ctx) {
		writeMaxAndClose(ctx, hs.conn, hs.isV1)
		return
	}
	client := hs.newClient(ctx, false)
	if hs.settingTrue(ctx, "publicAccess") {
		slog.Debug("ws: listener authenticated via public access")
		hs.welcomeAndServe(ctx, client) // no grants: receives everything
		return
	}
	claims, user, ok := hs.signIn(ctx, listenerRoleAllowed)
	if !ok {
		return
	}
	if hs.userAtLimit(user) {
		writeMaxAndClose(ctx, hs.conn, hs.isV1)
		return
	}
	client.adopt(ctx, claims, user)
	client.grants = parseGrants(user.SystemsJson)
	slog.Debug("ws: listener authenticated via jwt", "user_id", user.ID, "grants", len(client.grants), "v1", hs.isV1)
	hs.welcomeAndServe(ctx, client)
}

// admin runs an admin connection: sign-in with the admin role every time.
func (hs *handshake) admin(ctx context.Context) {
	claims, user, ok := hs.signIn(ctx, adminRoleAllowed)
	if !ok {
		return
	}
	slog.Debug("ws: admin authenticated via first-message JWT", "user_id", claims.UserID, "v1", hs.isV1)
	client := hs.newClient(ctx, true)
	client.adopt(ctx, claims, user)
	client.serve(ctx)
}

func listenerRoleAllowed(role string) bool {
	return role == auth.RoleListener || role == auth.RoleAdmin
}

func adminRoleAllowed(role string) bool { return role == auth.RoleAdmin }

func (hs *handshake) newClient(ctx context.Context, isAdmin bool) *Client {
	protocol := protocolLegacy
	if hs.isV1 {
		protocol = protocolV1
	}
	return &Client{
		hub:             hs.hub,
		conn:            hs.conn,
		send:            make(chan []byte, sendBufSize),
		isAdmin:         isAdmin,
		queries:         hs.queries,
		protocolVersion: protocol,
		connID:          connections.NewID(),
		remote:          connections.ClientFrom(ctx),
	}
}

func (hs *handshake) welcomeAndServe(ctx context.Context, c *Client) {
	if err := c.sendWelcome(ctx); err != nil {
		slog.Error("ws: failed to send welcome", "error", err)
		hs.conn.Close(websocket.StatusInternalError, "")
		return
	}
	c.serve(ctx)
}

// serverFull reports whether the maxClients setting, when above zero, is reached.
func (hs *handshake) serverFull(ctx context.Context) bool {
	s, err := hs.queries.GetSetting(ctx, "maxClients")
	if err != nil {
		return false
	}
	maxClients, err := strconv.Atoi(s.Value)
	return err == nil && maxClients > 0 && hs.hub.ClientCount() >= maxClients
}

func (hs *handshake) settingTrue(ctx context.Context, key string) bool {
	s, err := hs.queries.GetSetting(ctx, key)
	return err == nil && s.Value == "true"
}

// userAtLimit reports whether the account's own connection limit is reached.
func (hs *handshake) userAtLimit(user db.User) bool {
	return user.Limit.Valid && user.Limit.Int64 > 0 &&
		int64(hs.hub.countByUser(user.ID)) >= user.Limit.Int64
}

// signIn reads the first frame's JWT and checks it and its account. When
// it fails, the connection has already been answered and closed.
func (hs *handshake) signIn(ctx context.Context, roleAllowed func(string) bool) (*auth.Claims, db.User, bool) {
	token, ok := hs.readToken(ctx)
	if !ok {
		return nil, db.User{}, false
	}
	claims, ok := hs.checkToken(token, roleAllowed)
	if !ok {
		sendExpiredAndClose(ctx, hs.conn, hs.isV1)
		return nil, db.User{}, false
	}
	user, problem := loadAccount(ctx, hs.queries, claims.UserID)
	if problem != "" {
		slog.Info("ws: account refused", "channel", hs.channel, "user_id", claims.UserID, "reason", problem)
		sendExpiredAndClose(ctx, hs.conn, hs.isV1)
		return nil, db.User{}, false
	}
	return claims, user, true
}

// readToken waits up to authTimeout for the first frame and takes the JWT
// from it, closing the connection when there is none.
func (hs *handshake) readToken(ctx context.Context) (string, bool) {
	authCtx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	typ, data, err := hs.conn.Read(authCtx)
	if err != nil {
		slog.Info("ws: auth timeout or read error", "channel", hs.channel, "error", err)
		hs.conn.Close(websocket.StatusPolicyViolation, "auth timeout")
		return "", false
	}
	if typ != websocket.MessageText {
		hs.conn.Close(websocket.StatusPolicyViolation, "expected text message")
		return "", false
	}
	token, ok := extractAuthToken(data)
	if !ok {
		hs.conn.Close(websocket.StatusPolicyViolation, "invalid message")
	}
	return token, ok
}

func (hs *handshake) checkToken(token string, roleAllowed func(string) bool) (*auth.Claims, bool) {
	claims, err := auth.ParseToken(token)
	switch {
	case err != nil:
		slog.Info("ws: invalid JWT", "channel", hs.channel)
	case auth.Tokens.Rejects(claims):
		slog.Info("ws: revoked JWT", "channel", hs.channel, "jti", claims.ID)
	case !roleAllowed(claims.Role):
		slog.Info("ws: role not allowed", "channel", hs.channel, "role", claims.Role)
	default:
		return claims, true
	}
	return nil, false
}

// loadAccount reads the account and says why it may not be connected
// ("not found", "disabled", "expired"), or "" when it may.
func loadAccount(ctx context.Context, queries *db.Queries, userID int64) (db.User, string) {
	user, err := queries.GetUser(ctx, userID)
	switch {
	case err != nil:
		return user, "not found"
	case user.Disabled != 0:
		return user, "disabled"
	case user.Expiration.Valid && user.Expiration.Int64 > 0 && time.Now().Unix() > user.Expiration.Int64:
		return user, "expired"
	}
	return user, ""
}

// extractAuthToken pulls the JWT out of the first frame of the handshake:
// on both protocols a JSON array whose first element is the token.
func extractAuthToken(data []byte) (string, bool) {
	cmd, _, err := ParseCommand(data)
	if err != nil {
		return "", false
	}
	return cmd, true
}

// writeMaxAndClose emits the version-appropriate "rejected" frame and
// closes the connection cleanly.
func writeMaxAndClose(ctx context.Context, conn *websocket.Conn, isV1 bool) {
	var msg []byte
	if isV1 {
		msg, _ = NewRejectedV1("max_clients")
	} else {
		msg, _ = NewMAXMessage()
	}
	_ = conn.Write(ctx, websocket.MessageText, msg)
	conn.Close(websocket.StatusNormalClosure, "max clients reached")
}

// sendExpiredAndClose sends a session-expired frame in the protocol
// version negotiated by the handler and closes the connection. It runs
// before a Client struct exists (during the auth handshake), so the
// caller passes isV1 explicitly.
func sendExpiredAndClose(ctx context.Context, conn *websocket.Conn, isV1 bool) {
	var msg []byte
	if isV1 {
		msg, _ = NewSessionExpiredV1()
	} else {
		msg, _ = NewXPRMessage()
	}
	_ = conn.Write(ctx, websocket.MessageText, msg)
	conn.Close(websocket.StatusPolicyViolation, "auth failed")
}
