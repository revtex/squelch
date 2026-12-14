package calls

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/revtex/squelch/internal/ingest"
)

// PostCallUpload handles POST /api/call-upload and /api/trunk-recorder-call-upload.
//
//	@Summary		Upload a call recording
//	@Description	Ingest a radio call with audio and metadata. Requires a valid API key.
//	@Tags			Upload
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		APIKeyAuth
//	@Param			audio			formData	file	true	"Audio file"
//	@Param			dateTime		formData	int		true	"Unix timestamp of the call"
//	@Param			systemId		formData	int		true	"Radio system ID"
//	@Param			talkgroupId		formData	int		true	"Talkgroup ID"
//	@Param			source			formData	int		false	"Source unit ID"
//	@Param			frequency		formData	int		false	"Frequency in Hz"
//	@Param			duration		formData	number	false	"Call duration in seconds"
//	@Param			talkgroupLabel	formData	string	false	"Talkgroup label for auto-populate"
//	@Param			talkgroupTag	formData	string	false	"Talkgroup tag name"
//	@Param			talkgroupGroup	formData	string	false	"Talkgroup group name"
//	@Param			talkgroupName	formData	string	false	"Talkgroup display name"
//	@Param			systemLabel		formData	string	false	"System label"
//	@Param			patches			formData	string	false	"JSON array of patched talkgroup IDs"
//	@Param			audioName		formData	string	false	"Original audio file name"
//	@Param			audioType		formData	string	false	"Audio MIME type"
//	@Param			site			formData	string	false	"Site identifier"
//	@Param			channel			formData	string	false	"Channel identifier"
//	@Param			decoder			formData	string	false	"Decoder software name"
//	@Param			errorCount		formData	int		false	"Decoding error count"
//	@Param			spikeCount		formData	int		false	"Signal spike count"
//	@Success		200	{object}	object{id=int64}			"Call ingested successfully"
//	@Failure		400	{object}	ErrorResponse			"Bad request"
//	@Failure		401	{object}	ErrorResponse			"API key required"
//	@Failure		403	{object}	ErrorResponse			"API key not permitted for this system"
//	@Failure		429	{object}	ErrorResponse			"Rate limit exceeded"
//	@Failure		500	{object}	ErrorResponse			"Internal server error"
//	@Router			/call-upload [post]
//	@Router			/trunk-recorder-call-upload [post]
func (h *Handler) PostCallUpload(c *gin.Context) {
	slog.Debug("call-upload: request received", "ip", c.ClientIP())
	apiKeyID, ok := h.admitUpload(c, "legacy", legacyRefusal)
	if !ok {
		return
	}
	call, ok := legacyCall(c, apiKeyID)
	if !ok {
		return
	}
	res, err := h.ingest.Ingest(c.Request.Context(), call)
	legacyReply(c, res, err)
}

// legacyRefusal writes rdio-scanner's {"error": "<message>"}.
func legacyRefusal(c *gin.Context, e uploadError) {
	c.JSON(e.status, gin.H{"error": e.message})
}

// legacyCall reads a legacy upload into an ingest.Call, or answers it and returns false.
//
// SDRTrunk and other rdio-scanner clients test their API key with a POST of partial data, and
// take rdio-scanner's plain-text 417 "Incomplete call data: <reason>" as success; Trunk
// Recorder sends test=1. Both get the same answer here.
func legacyCall(c *gin.Context, apiKeyID int64) (*ingest.Call, bool) {
	if c.PostForm("test") == "1" {
		c.String(http.StatusOK, "Incomplete call data: no talkgroup\n")
		return nil, false
	}
	if reason := incompleteReason(c); reason != "" {
		slog.Warn("call-upload: incomplete data", "reason", reason, "api_key_id", apiKeyID)
		c.String(http.StatusExpectationFailed, "Incomplete call data: %s\n", reason)
		return nil, false
	}
	call := formCall(c, "legacy", numberFields{frequency: "frequency", duration: "duration", source: "source"})
	if !readLegacyKeys(c, call) {
		return nil, false
	}
	file, _ := c.FormFile("audio") // incompleteReason found it
	call.Audio = uploadedAudio{file: file}
	call.APIKeyID = sql.NullInt64{Int64: apiKeyID, Valid: true}
	return call, true
}

// incompleteReason is why an upload is incomplete, "" when it is not. Like rdio-scanner's
// IsValid, every check runs and the last failing one wins, so SDRTrunk's key test (a system
// and nothing else) always gets "no talkgroup", which SDRTrunk looks for.
func incompleteReason(c *gin.Context) string {
	reason := ""
	if _, err := c.FormFile("audio"); err != nil {
		reason = "no audio"
	}
	if c.PostForm("dateTime") == "" {
		reason = "no datetime"
	}
	if legacyField(c, "systemId", "system") == "" {
		reason = "no system"
	}
	if legacyField(c, "talkgroupId", "talkgroup") == "" {
		reason = "no talkgroup"
	}
	return reason
}

// legacyField is a form field, or its alias when it is missing: Trunk Recorder's
// rdioscanner_uploader sends system and talkgroup for systemId and talkgroupId.
func legacyField(c *gin.Context, name, alias string) string {
	if v := c.PostForm(name); v != "" {
		return v
	}
	return c.PostForm(alias)
}

// readLegacyKeys reads the time, System and Talkgroup into call, or answers 400 and returns false.
func readLegacyKeys(c *gin.Context, call *ingest.Call) bool {
	t, ok := legacyTime(c.PostForm("dateTime"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dateTime: expected unix timestamp or ISO 8601"})
		return false
	}
	systemID, err := strconv.ParseInt(legacyField(c, "systemId", "system"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid systemId"})
		return false
	}
	talkgroupID, err := strconv.ParseInt(legacyField(c, "talkgroupId", "talkgroup"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid talkgroupId"})
		return false
	}
	call.Time, call.SystemID, call.TalkgroupID = t, systemID, talkgroupID
	return true
}

// legacyTime reads dateTime: Unix seconds (Trunk Recorder, SDRTrunk) or ISO 8601 (voxcall),
// to the whole second.
func legacyTime(s string) (time.Time, bool) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0), true
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Unix(t.Unix(), 0), true
		}
	}
	return time.Time{}, false
}

// legacyRefusals are the legacy replies for a Call ingest did not accept.
var legacyRefusals = map[ingest.Outcome]struct {
	status int
	body   gin.H
}{
	ingest.Forbidden:         {http.StatusForbidden, gin.H{"error": "API key not permitted for this system"}},
	ingest.SystemNotFound:    {http.StatusBadRequest, gin.H{"error": "system not found"}},
	ingest.TalkgroupNotFound: {http.StatusBadRequest, gin.H{"error": "talkgroup not found"}},
	ingest.Blacklisted:       {http.StatusOK, gin.H{"message": "blacklisted"}},
	ingest.Duplicate:         {http.StatusOK, gin.H{"message": "duplicate call rejected"}},
}

// legacyReply answers with what became of the Call.
func legacyReply(c *gin.Context, res ingest.Result, err error) {
	if err != nil {
		slog.Error("upload: ingest failed", "via", "legacy", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": internalMessage(err)})
		return
	}
	if res.Outcome == ingest.Accepted {
		c.JSON(http.StatusOK, gin.H{"id": res.CallID, "message": "Call imported successfully."})
		return
	}
	reply := legacyRefusals[res.Outcome]
	c.JSON(reply.status, reply.body)
}

// internalMessage is the reply text for an ingest error.
func internalMessage(err error) string {
	if errors.Is(err, ingest.ErrStoreAudio) {
		return "failed to store audio"
	}
	return "internal error"
}
