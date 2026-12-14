package calls

import (
	"context"
	"database/sql"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/revtex/squelch/internal/audio"
	"github.com/revtex/squelch/internal/auth"
	"github.com/revtex/squelch/internal/handler/shared"
	"github.com/revtex/squelch/internal/ingest"
)

// The parts both upload endpoints share: admitting the API key, reading the form into an
// ingest.Call, and the uploaded audio. Each endpoint keeps its own field names, validation
// and replies (upload.go, upload_v1.go).

// uploadError is a refused upload: the status, the v1 error code, the message and its details.
type uploadError struct {
	status        int
	code, message string
	details       map[string]any
}

// refusal writes an uploadError in an endpoint's own error shape.
type refusal func(c *gin.Context, e uploadError)

// uploadEndpoint is what differs between the legacy and the v1 upload: its name in logs and
// in the Call's Via, its error shape, and the names of its number fields.
type uploadEndpoint struct {
	via     string
	refuse  refusal
	numbers numberFields
}

var (
	legacyUpload = uploadEndpoint{via: "legacy", refuse: legacyRefusal,
		numbers: numberFields{frequency: "frequency", duration: "duration", source: "source"}}
	v1Upload = uploadEndpoint{via: "v1", refuse: v1Refusal,
		numbers: numberFields{frequency: "frequencyHz", duration: "durationMs", source: "unitId"}}
)

// admitUpload returns the API key APIKeyAuth found, once its upload rate allows another Call.
// Otherwise it refuses the request and returns false.
func (h *Handler) admitUpload(c *gin.Context, ep uploadEndpoint) (int64, bool) {
	refuse := ep.refuse
	v, exists := c.Get("apiKeyID")
	if !exists {
		refuse(c, uploadError{http.StatusUnauthorized, shared.CodeInvalidCredentials, "API key required", nil})
		return 0, false
	}
	apiKeyID, ok := v.(int64)
	if !ok {
		refuse(c, uploadError{http.StatusInternalServerError, shared.CodeInternalError, "internal error", nil})
		return 0, false
	}
	if !h.getLimiter(apiKeyID, h.callRate(c)).allow() {
		slog.Warn("upload: rate limit exceeded", "via", ep.via, "api_key_id", apiKeyID)
		refuse(c, uploadError{http.StatusTooManyRequests, shared.CodeRateLimited, "rate limit exceeded",
			map[string]any{"retryAfterSeconds": 60}})
		return 0, false
	}
	return apiKeyID, true
}

// callRate is the key's Calls per minute: its own rate, else the apiKeyCallRate setting, else
// the default, never above the maximum.
func (h *Handler) callRate(c *gin.Context) int {
	if v, ok := c.Get("apiKeyCallRate"); ok {
		if rate, ok := v.(int64); ok && rate > 0 {
			return min(int(rate), maxCallRatePerMin)
		}
	}
	if r, err := strconv.Atoi(shared.GetSettingValue(c, h.queries, "apiKeyCallRate")); err == nil && r > 0 {
		return min(r, maxCallRatePerMin)
	}
	return defaultCallRatePerMin
}

// numberFields are the form names of the optional numbers whose names differ between the
// legacy and the v1 endpoint.
type numberFields struct {
	frequency, duration, source string
}

// formCall reads the fields both endpoints share, and the endpoint's own number fields, into
// an ingest.Call. The caller sets the IDs, the time and the audio.
func formCall(c *gin.Context, ep uploadEndpoint) *ingest.Call {
	names := ep.numbers
	return &ingest.Call{
		Via:         ep.via,
		SystemLabel: c.PostForm("systemLabel"),
		Talkgroup: ingest.TalkgroupInfo{Label: c.PostForm("talkgroupLabel"), Name: c.PostForm("talkgroupName"),
			Tag: c.PostForm("talkgroupTag"), Group: c.PostForm("talkgroupGroup")},
		Frequency: formInt(c, names.frequency), Duration: formInt(c, names.duration), Source: formInt(c, names.source),
		ErrorCount: formInt(c, "errorCount"), SpikeCount: formInt(c, "spikeCount"),
		Sources: formString(c, "sources"), Frequencies: formString(c, "frequencies"), Patches: formString(c, "patches"),
		Site: formString(c, "site"), Channel: formString(c, "channel"), Decoder: formString(c, "decoder"),
		TalkerAlias:  formString(c, "talkerAlias"),
		MayUseSystem: func(exists bool, systemDBID int64) bool { return apiKeyMayUpload(c, exists, systemDBID) },
	}
}

// formInt is an optional whole-number field; missing or not a number is NULL.
func formInt(c *gin.Context, name string) sql.NullInt64 {
	n, err := strconv.ParseInt(c.PostForm(name), 10, 64)
	return sql.NullInt64{Int64: n, Valid: err == nil}
}

// formString is an optional text field; empty is NULL.
func formString(c *gin.Context, name string) sql.NullString {
	v := c.PostForm(name)
	return sql.NullString{String: v, Valid: v != ""}
}

// uploadedAudio is the form's audio file.
type uploadedAudio struct {
	file *multipart.FileHeader
}

func (a uploadedAudio) Store(ctx context.Context, p *audio.Processor, mode audio.ConversionMode,
	preset audio.EncodingPreset) (string, error) {
	return p.Store(ctx, a.file, mode, preset)
}

// Type is the part's Content-Type when it is a known audio type, so a client can't put any
// MIME type it likes into the database; anything else is application/octet-stream.
func (a uploadedAudio) Type() string {
	switch t := a.file.Header.Get("Content-Type"); t {
	case "audio/mpeg", "audio/mp3", "audio/wav", "audio/x-wav", "audio/ogg", "audio/aac",
		"audio/m4a", "audio/mp4", "audio/x-m4a", "audio/opus":
		return t
	default:
		return "application/octet-stream"
	}
}

// apiKeyMayUpload reports whether the authenticated API key may upload to a
// system. Unscoped keys may upload anywhere; a scoped key may upload only to
// an existing system in its scope, so it can never auto-create one.
func apiKeyMayUpload(c *gin.Context, systemExists bool, systemDBID int64) bool {
	v, scoped := c.Get(auth.APIKeySystemsContextKey)
	if !scoped {
		return true
	}
	grants, _ := v.([]auth.SystemGrant)
	if grants == nil {
		grants = auth.DenyAllGrants()
	}
	return systemExists && auth.GrantsIncludeSystem(grants, systemDBID)
}
