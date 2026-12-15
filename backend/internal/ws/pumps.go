// Package ws — a Client's read loop (inbound frames, either framing) and
// write loop (queued frames, pings, and the periodic account re-check).
package ws

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/coder/websocket"
	"github.com/revtex/squelch/internal/connections"
)

// readPump reads messages from the WebSocket connection.
func (c *Client) readPump(ctx context.Context) {
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close(websocket.StatusNormalClosure, "")
	}()
	c.conn.SetReadLimit(c.readLimit())
	for {
		typ, data, err := c.conn.Read(ctx)
		if err != nil {
			c.logReadError(err)
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		if c.isV1() {
			c.dispatchV1(ctx, data)
		} else {
			c.dispatchLegacy(ctx, data)
		}
	}
}

func (c *Client) readLimit() int64 {
	if c.isAdmin {
		return maxAdminMessageSize
	}
	return maxListenerMessageSize
}

// logReadError logs why the read loop ended, quietly for ordinary ends.
func (c *Client) logReadError(err error) {
	switch {
	case errors.Is(err, context.Canceled) || websocket.CloseStatus(err) != -1:
		// Clean disconnect or normal close — nothing to log.
	case isOrdinaryDisconnect(err):
		slog.Debug("ws: connection dropped", "error", err, "admin", c.isAdmin)
	default:
		// An unexpected read failure (oversized frame, malformed framing):
		// warn so it surfaces in operator dashboards.
		slog.Warn("ws: read error", "error", err, "admin", c.isAdmin)
	}
}

// dispatchLegacy routes one inbound array-framed message.
func (c *Client) dispatchLegacy(ctx context.Context, data []byte) {
	cmd, payload, err := ParseCommand(data)
	if err != nil {
		return
	}
	switch cmd {
	case CmdLFM:
		slog.Debug("ws: received command", "cmd", cmd)
		c.echoLegacyFeedMap(payload)
	case CmdADMREQ:
		c.legacyAdminRequest(ctx, payload)
	default:
		slog.Warn("ws: received unknown command", "cmd", cmd)
	}
}

// echoLegacyFeedMap sends a client's live feed map back to it.
func (c *Client) echoLegacyFeedMap(payload json.RawMessage) {
	if payload == nil {
		return
	}
	var fm map[string]any
	if err := json.Unmarshal(payload, &fm); err != nil {
		return
	}
	if msg, err := NewLFMMessage(fm); err == nil {
		c.trySend(msg)
	}
}

func (c *Client) legacyAdminRequest(ctx context.Context, payload json.RawMessage) {
	if !c.isAdmin {
		slog.Warn("ws: non-admin client sent ADM_REQ")
		return
	}
	if payload == nil {
		slog.Warn("ws: ADM_REQ with nil payload")
		return
	}
	var req adminRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		slog.Warn("ws: failed to parse ADM_REQ payload", "error", err)
		return
	}
	if req.ReqID == "" {
		slog.Warn("ws: ADM_REQ missing reqId")
		return
	}
	c.handleAdminRequest(ctx, req)
}

// dispatchV1 routes a single inbound v1 (JSON-object framed) message from
// this client, keyed off the "type" discriminator.
func (c *Client) dispatchV1(ctx context.Context, data []byte) {
	var env nativeEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		slog.Warn("ws: failed to parse v1 envelope", "error", err)
		return
	}
	switch env.Type {
	case TypeFeedMapUpdate:
		c.echoFeedMapV1(data)
	case TypeAdminRequest:
		c.v1AdminRequest(ctx, data)
	default:
		slog.Warn("ws: received unknown v1 message type", "type", env.Type)
	}
}

// echoFeedMapV1 sends the feed map back as a snapshot, so the client
// confirms its own state.
func (c *Client) echoFeedMapV1(data []byte) {
	var u nativeFeedMapUpdate
	if err := json.Unmarshal(data, &u); err != nil {
		slog.Warn("ws: failed to parse listener.feedMap.update", "error", err)
		return
	}
	if msg, err := NewFeedMapSnapshotV1(u.FeedMap); err == nil {
		c.trySend(msg)
	}
}

func (c *Client) v1AdminRequest(ctx context.Context, data []byte) {
	if !c.isAdmin {
		slog.Warn("ws: non-admin client sent admin.request")
		return
	}
	var req nativeAdminRequest
	if err := json.Unmarshal(data, &req); err != nil {
		slog.Warn("ws: failed to parse admin.request", "error", err)
		return
	}
	if req.ReqID == "" {
		slog.Warn("ws: admin.request missing reqId")
		return
	}
	c.handleAdminRequest(ctx, adminRequest{ReqID: req.ReqID, Op: req.Op, Params: req.Params})
}

// writePump sends messages from the send channel to the WebSocket connection,
// pings for keepalive, and re-checks a signed-in account every 5 minutes.
func (c *Client) writePump(ctx context.Context) {
	pingTicker := time.NewTicker(pingPeriod)
	revalidate, stopRevalidate := c.revalidateTicks()
	defer func() {
		pingTicker.Stop()
		stopRevalidate()
		c.conn.Close(websocket.StatusNormalClosure, "")
	}()
	for {
		var ok bool
		select {
		case <-ctx.Done():
			return
		case msg, open := <-c.send:
			ok = open && c.writeFrame(ctx, msg) // a closed channel means the hub let go
		case <-pingTicker.C:
			ok = c.ping(ctx)
		case <-revalidate:
			ok = c.revalidate(ctx)
		}
		if !ok {
			return
		}
	}
}

// revalidateTicks ticks every revalidatePeriod for a signed-in client and
// never for a public one.
func (c *Client) revalidateTicks() (<-chan time.Time, func()) {
	if c.userID == 0 || c.queries == nil {
		return nil, func() {}
	}
	t := time.NewTicker(revalidatePeriod)
	return t.C, t.Stop
}

func (c *Client) writeFrame(ctx context.Context, msg []byte) bool {
	writeCtx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return c.conn.Write(writeCtx, websocket.MessageText, msg) == nil
}

func (c *Client) ping(ctx context.Context) bool {
	pingCtx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return c.conn.Ping(pingCtx) == nil
}

// revalidate reports whether the account may stay connected; when it may
// not, the client is told its session expired and the connection closes.
func (c *Client) revalidate(ctx context.Context) bool {
	_, problem := loadAccount(ctx, c.queries, c.userID)
	if problem == "" {
		return true
	}
	slog.Info("ws: revalidation failed, disconnecting", "user_id", c.userID, "reason", problem)
	c.hub.conns.SetCloseReason(c.connID, connections.ReasonRevalidation)
	sendExpiredAndClose(ctx, c.conn, c.isV1())
	return false
}

// isOrdinaryDisconnect reports whether a read failed only because the peer
// went away without a close frame (tab closed, phone asleep, network lost)
// or because we closed the connection ourselves. Browsers and phones do
// this all the time, so it is not worth a warning.
func isOrdinaryDisconnect(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed)
}
