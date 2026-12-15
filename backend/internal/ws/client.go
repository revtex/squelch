// Package ws — a WebSocket client connection (listener or admin): its
// state, how it sends, and how it starts serving. The upgrade and sign-in
// are in handshake.go, the read and write loops in pumps.go.
package ws

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/connections"
	"github.com/revtex/squelch/internal/db"
)

const (
	writeWait   = 10 * time.Second
	pingPeriod  = 30 * time.Second
	sendBufSize = 256
	authTimeout = 10 * time.Second
	// maxListenerMessageSize caps inbound frames from listener clients.
	// Listeners only ever send tiny control frames (auth token, LFM updates),
	// so the limit stays small to bound memory per untrusted connection.
	maxListenerMessageSize = 4096
	// maxAdminMessageSize caps inbound frames from authenticated admin
	// clients. Admin operations (notably import.config) carry full backup
	// payloads — settings, systems, talkgroups, downstreams, API keys —
	// which routinely exceed the listener cap. Admins are authenticated
	// and trusted, so a much larger limit is acceptable here.
	maxAdminMessageSize = 16 << 20 // 16 MiB
	revalidatePeriod    = 5 * time.Minute
)

// Protocol version markers attached to a Client at connect time. The hub
// fan-out uses this to pick the correct wire encoding (legacy 3-letter
// array frames vs. native JSON-object frames). The empty string defaults
// to legacy for back-compat with code paths that don't set the field.
const (
	protocolLegacy = ""
	protocolV1     = "v1"
)

// systemGrant represents a system-level grant with optional talkgroup filtering.
type systemGrant = auth.SystemGrant

// Client represents a single WebSocket connection.
type Client struct {
	hub     *Hub
	conn    *websocket.Conn
	send    chan []byte
	grants  []systemGrant // nil = receive all; empty non-nil = receive nothing
	isAdmin bool
	userID  int64
	jti     string      // JWT token ID, for single-session disconnect
	queries *db.Queries // for periodic account revalidation

	// connID, remote, username, role and familyID describe the connection
	// to the admin's connection list. All are set before hub.Register and
	// never change afterwards.
	connID   string
	remote   connections.Client
	username string
	role     string
	familyID string
	native   bool

	// protocolVersion selects the on-wire encoding for messages sent to
	// this client. Set once at connect time by the handler that accepted
	// the upgrade; never mutated afterwards.
	protocolVersion string

	// Drop counter for slow-client telemetry. Incremented whenever a
	// broadcast / send-site drops a message because the send buffer is full.
	dropCount atomic.Int64

	// closeOnce ensures c.send is closed exactly once even if multiple
	// shutdown paths race (hub unregister + closeAll, stale Register after
	// shutdown, etc.). See trySend for the panic-safe write counterpart.
	closeOnce sync.Once
}

// closeSend closes c.send at most once. Safe to call from any goroutine.
func (c *Client) closeSend() {
	c.closeOnce.Do(func() { close(c.send) })
}

// trySend enqueues data on c.send without blocking. If the buffer is full
// the message is dropped and the drop counter is incremented (with a periodic
// warning log). Writes to a closed channel are recovered so a racing
// shutdown path cannot crash the process.
func (c *Client) trySend(data []byte) {
	defer func() {
		// Recover silently from "send on closed channel" — the connection is
		// already shutting down and the message is discarded. Any other panic
		// type would bubble up normally since this is a deferred recover.
		_ = recover()
	}()
	select {
	case c.send <- data:
	default:
		n := c.dropCount.Add(1)
		if n%100 == 0 {
			slog.Warn("ws: slow client dropping messages",
				"client_ptr", fmt.Sprintf("%p", c),
				"user_id", c.userID,
				"is_admin", c.isAdmin,
				"drop_count", n,
			)
		}
	}
}

// isV1 reports whether this client negotiated the native v1 protocol.
func (c *Client) isV1() bool { return c.protocolVersion == protocolV1 }

// isNativeSession reports whether the device session behind a token is the
// Squelch app. Only the login knows (the app does not mark its WebSocket
// upgrade), so it is read back from the refresh family.
func isNativeSession(ctx context.Context, queries *db.Queries, familyID string) bool {
	if familyID == "" {
		return false
	}
	n, err := queries.IsNativeRefreshFamily(ctx, familyID)
	return err == nil && n != 0
}

// connInfo describes this client for the connection registry.
func (c *Client) connInfo() connections.Conn {
	kind := connections.KindListener
	if c.isAdmin {
		kind = connections.KindAdmin
	}
	return connections.Conn{
		ID:       c.connID,
		Kind:     kind,
		UserID:   c.userID,
		Username: c.username,
		Role:     c.role,
		JTI:      c.jti,
		FamilyID: c.familyID,
		Client:   c.remote,
		Native:   c.native,
		Protocol: c.protocolVersion,
	}
}

// encodeSessionExpired returns the wire bytes for a session-expired
// notification in the protocol negotiated by this client.
func (c *Client) encodeSessionExpired() []byte {
	if c.isV1() {
		b, _ := NewSessionExpiredV1()
		return b
	}
	b, _ := NewXPRMessage()
	return b
}

// CanReceive reports whether this client is authorized to receive a call for
// the given system and talkgroup. Nil grants allow everything; an empty
// non-nil list (unparseable systems_json) allows nothing.
func (c *Client) CanReceive(systemID, talkgroupID int64) bool {
	return auth.HasSystemAccess(c.grants, systemID, talkgroupID)
}

// parseGrants parses systems_json into a slice of systemGrant.
func parseGrants(systemsJSON sql.NullString) []systemGrant {
	return auth.ParseSystemGrants(systemsJSON)
}

// adopt records who signed in on this connection.
func (c *Client) adopt(ctx context.Context, claims *auth.Claims, user db.User) {
	c.userID = user.ID
	c.jti = claims.ID
	c.username = user.Username
	c.role = user.Role
	c.familyID = claims.FamilyID
	c.native = isNativeSession(ctx, c.queries, claims.FamilyID)
}

// serve registers the client and runs it until the connection ends.
func (c *Client) serve(ctx context.Context) {
	c.hub.Register(c)
	go c.writePump(ctx)
	c.readPump(ctx)
}
