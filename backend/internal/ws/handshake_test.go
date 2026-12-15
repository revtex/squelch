package ws

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/db"
)

// wsHarness runs one upgrade handler against an in-memory database and a
// running hub, so a test can dial it and read what the server answers.
type wsHarness struct {
	t   *testing.T
	ctx context.Context
	q   *db.Queries
	hub *Hub
	url string
}

func newWSHarness(t *testing.T, handler func(*Hub, *db.Queries) http.HandlerFunc) *wsHarness {
	t.Helper()
	q := newWSTestDB(t)
	hub := NewHub(q, "test-version")
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)
	srv := httptest.NewServer(handler(hub, q))
	t.Cleanup(func() {
		cancel()
		srv.Close()
	})
	return &wsHarness{t: t, ctx: ctx, q: q, hub: hub, url: "ws" + srv.URL[len("http"):]}
}

func (h *wsHarness) setting(key, value string) {
	h.t.Helper()
	if err := h.q.UpsertSetting(h.ctx, db.UpsertSettingParams{Key: key, Value: value}); err != nil {
		h.t.Fatalf("upsert %s: %v", key, err)
	}
}

// user creates an account, lets edit change it first, and returns a token for it.
func (h *wsHarness) user(role string, edit func(*db.CreateUserParams)) (int64, string) {
	h.t.Helper()
	now := time.Now().Unix()
	p := db.CreateUserParams{Username: "u" + role, PasswordHash: "unused", Role: role, CreatedAt: now, UpdatedAt: now}
	if edit != nil {
		edit(&p)
	}
	id, err := h.q.CreateUser(h.ctx, p)
	if err != nil {
		h.t.Fatalf("create user: %v", err)
	}
	token, _, err := auth.GenerateToken(id, p.Username, role, 0)
	if err != nil {
		h.t.Fatalf("generate token: %v", err)
	}
	return id, token
}

func (h *wsHarness) dial() *websocket.Conn {
	h.t.Helper()
	conn, _, err := websocket.Dial(h.ctx, h.url, nil)
	if err != nil {
		h.t.Fatalf("dial: %v", err)
	}
	h.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func (h *wsHarness) write(conn *websocket.Conn, frame any) {
	h.t.Helper()
	b, _ := json.Marshal(frame)
	if err := conn.Write(h.ctx, websocket.MessageText, b); err != nil {
		h.t.Fatalf("write: %v", err)
	}
}

// signIn dials and sends token as the first frame.
func (h *wsHarness) signIn(token string) *websocket.Conn {
	conn := h.dial()
	h.write(conn, []any{token})
	return conn
}

// next reads one frame and names it: the command of a legacy array frame,
// or the type of a v1 object frame.
func (h *wsHarness) next(conn *websocket.Conn) string {
	h.t.Helper()
	data := readTextMessage(h.ctx, h.t, conn, 5*time.Second)
	if len(data) > 0 && data[0] == '[' {
		return extractCommand(h.t, data)
	}
	var env struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		h.t.Fatalf("unmarshal frame: %v (data=%s)", err, data)
	}
	return env.Type
}

func (h *wsHarness) expect(conn *websocket.Conn, want ...string) {
	h.t.Helper()
	for _, w := range want {
		if got := h.next(conn); got != w {
			h.t.Fatalf("frame = %q, want %q", got, w)
		}
	}
}

// waitFor polls until cond holds, since the hub registers clients on its own goroutine.
func (h *wsHarness) waitFor(cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			h.t.Fatal("timed out waiting for the hub")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func disabled(p *db.CreateUserParams) { p.Disabled = 1 }

func expiredAccount(p *db.CreateUserParams) {
	p.Expiration = sql.NullInt64{Int64: time.Now().Add(-time.Hour).Unix(), Valid: true}
}

func TestListenerHandshake_Refusals(t *testing.T) {
	cases := []struct {
		name    string
		handler func(*Hub, *db.Queries) http.HandlerFunc
		edit    func(*db.CreateUserParams)
		bad     bool
		want    string
	}{
		{"legacy bad token", HandleListenerWS, nil, true, CmdXPR},
		{"legacy disabled", HandleListenerWS, disabled, false, CmdXPR},
		{"legacy expired", HandleListenerWS, expiredAccount, false, CmdXPR},
		{"v1 bad token", HandleListenerWSv1, nil, true, TypeSessionExpired},
		{"v1 disabled", HandleListenerWSv1, disabled, false, TypeSessionExpired},
		{"v1 expired", HandleListenerWSv1, expiredAccount, false, TypeSessionExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newWSHarness(t, tc.handler)
			_, token := h.user(auth.RoleListener, tc.edit)
			if tc.bad {
				token = "not-a-jwt"
			}
			h.expect(h.signIn(token), tc.want)
		})
	}
}

func TestAdminHandshake_Refusals(t *testing.T) {
	cases := []struct {
		name    string
		handler func(*Hub, *db.Queries) http.HandlerFunc
		role    string
		edit    func(*db.CreateUserParams)
		want    string
	}{
		{"legacy disabled", HandleAdminWS, auth.RoleAdmin, disabled, CmdXPR},
		{"legacy expired", HandleAdminWS, auth.RoleAdmin, expiredAccount, CmdXPR},
		{"v1 listener role", HandleAdminWSv1, auth.RoleListener, nil, TypeSessionExpired},
		{"v1 disabled", HandleAdminWSv1, auth.RoleAdmin, disabled, TypeSessionExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newWSHarness(t, tc.handler)
			_, token := h.user(tc.role, tc.edit)
			h.expect(h.signIn(token), tc.want)
		})
	}
}

func TestListenerHandshake_FirstFrameNotACommand(t *testing.T) {
	h := newWSHarness(t, HandleListenerWS)
	conn := h.dial()
	if err := conn.Write(h.ctx, websocket.MessageText, []byte(`{"hello":1}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, _, err := conn.Read(h.ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %v, want policy violation (err=%v)", got, err)
	}
}

func TestListenerHandshake_UserLimit(t *testing.T) {
	h := newWSHarness(t, HandleListenerWS)
	id, token := h.user(auth.RoleListener, func(p *db.CreateUserParams) {
		p.Limit = sql.NullInt64{Int64: 1, Valid: true}
	})
	h.expect(h.signIn(token), CmdVER, CmdCFG)
	h.waitFor(func() bool { return h.hub.countByUser(id) == 1 })
	h.expect(h.signIn(token), CmdMAX)
}

func TestListenerHandshake_MaxClients(t *testing.T) {
	for _, tc := range []struct {
		name          string
		handler       func(*Hub, *db.Queries) http.HandlerFunc
		welcome, full string
	}{
		{"legacy", HandleListenerWS, CmdVER, CmdMAX},
		{"v1", HandleListenerWSv1, TypeWelcome, TypeRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newWSHarness(t, tc.handler)
			h.setting("publicAccess", "true")
			h.setting("maxClients", "1")
			h.expect(h.dial(), tc.welcome)
			h.waitFor(func() bool { return h.hub.ClientCount() == 1 })
			h.expect(h.dial(), tc.full)
		})
	}
}

func TestListenerV1_WelcomeAndFeedMapEcho(t *testing.T) {
	h := newWSHarness(t, HandleListenerWSv1)
	_, token := h.user(auth.RoleListener, nil)
	conn := h.signIn(token)
	h.expect(conn, TypeWelcome, TypeScannerConfig)
	h.write(conn, map[string]any{"type": TypeFeedMapUpdate, "feedMap": map[string]any{"1": true}})
	h.expect(conn, TypeFeedMapSnapshot)
}

func TestListenerLegacy_FeedMapEcho(t *testing.T) {
	h := newWSHarness(t, HandleListenerWS)
	_, token := h.user(auth.RoleListener, nil)
	conn := h.signIn(token)
	h.expect(conn, CmdVER, CmdCFG)
	h.write(conn, []any{CmdLFM, map[string]any{"1": true}})
	h.expect(conn, CmdLFM)
}

func TestAdminRequest_BothProtocols(t *testing.T) {
	t.Run("v1", func(t *testing.T) {
		h := newWSHarness(t, HandleAdminWSv1)
		_, token := h.user(auth.RoleAdmin, nil)
		conn := h.signIn(token)
		h.write(conn, map[string]any{"type": TypeAdminRequest, "reqId": "r1", "op": "logs.level"})
		h.expect(conn, TypeAdminResponse)
	})
	t.Run("legacy", func(t *testing.T) {
		h := newWSHarness(t, HandleAdminWS)
		_, token := h.user(auth.RoleAdmin, nil)
		conn := h.signIn(token)
		h.write(conn, []any{CmdADMREQ, map[string]any{"reqId": "r1", "op": "logs.level"}})
		h.expect(conn, CmdADMRES)
	})
}

func TestListenerSocket_RefusesAdminRequest(t *testing.T) {
	h := newWSHarness(t, HandleListenerWSv1)
	_, token := h.user(auth.RoleListener, nil)
	conn := h.signIn(token)
	h.expect(conn, TypeWelcome, TypeScannerConfig)
	// The request is dropped; the echo after it proves the socket is still read.
	h.write(conn, map[string]any{"type": TypeAdminRequest, "reqId": "r1", "op": "logs.level"})
	h.write(conn, map[string]any{"type": TypeFeedMapUpdate, "feedMap": map[string]any{}})
	h.expect(conn, TypeFeedMapSnapshot)
}
