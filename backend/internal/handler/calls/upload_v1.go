// The native /api/v1/calls upload endpoint. It differs from the legacy /api/call-upload in
// three ways:
//
//  1. Multipart field names are the native set: systemId, talkgroupId, startedAt, frequencyHz,
//     durationMs, unitId, talkerAlias, and so on. The legacy aliases (system, talkgroup,
//     dateTime, frequency, duration, source) are not accepted.
//  2. startedAt must be RFC 3339; Unix timestamps are refused with a 400 validation_failed.
//  3. Every 4xx and 5xx reply uses the v1 error envelope (shared.WriteAPIError). The key comes
//     only as Authorization: Bearer (APIKeyAuth and V1Marker), never as a form field.
//
// Everything after validation is the shared ingest service (internal/ingest).
package calls

import (
	"database/sql"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/revtex/squelch/internal/handler/shared"
	"github.com/revtex/squelch/internal/ingest"
)

// PostCallUploadV1 handles POST /api/v1/calls — the native upload endpoint.
//
//	@Summary		Upload a call recording (native v1)
//	@Description	Ingest a radio call with audio and metadata using the native field names. Requires Authorization: Bearer <api-key>. The startedAt field must be RFC 3339; unix timestamps are rejected.
//	@Tags			v1-Calls
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAPIKey
//	@Param			audio			formData	file	true	"Audio file"
//	@Param			startedAt		formData	string	true	"RFC 3339 start timestamp"
//	@Param			systemId		formData	int		true	"Radio system ID"
//	@Param			talkgroupId		formData	int		true	"Talkgroup ID"
//	@Param			unitId			formData	int		false	"Source unit ID"
//	@Param			frequencyHz		formData	int		false	"Frequency in Hz"
//	@Param			durationMs		formData	int		false	"Call duration in milliseconds"
//	@Param			talkgroupLabel	formData	string	false	"Talkgroup label"
//	@Param			talkgroupTag	formData	string	false	"Talkgroup tag name"
//	@Param			talkgroupGroup	formData	string	false	"Talkgroup group name"
//	@Param			talkgroupName	formData	string	false	"Talkgroup display name"
//	@Param			systemLabel		formData	string	false	"System label"
//	@Param			talkerAlias		formData	string	false	"OTA talker alias"
//	@Param			site			formData	string	false	"Site identifier"
//	@Param			channel			formData	string	false	"Channel identifier"
//	@Param			decoder			formData	string	false	"Decoder software name"
//	@Param			errorCount		formData	int		false	"Decoding error count"
//	@Param			spikeCount		formData	int		false	"Signal spike count"
//	@Param			sources			formData	string	false	"JSON array of per-segment source units"
//	@Param			frequencies		formData	string	false	"JSON array of per-segment frequencies"
//	@Param			patches			formData	string	false	"JSON array of patched talkgroup IDs"
//	@Success		200	{object}	object{id=int64,message=string}	"Call ingested"
//	@Failure		400	{object}	shared.APIErrorResponse	"Validation failed"
//	@Failure		401	{object}	shared.APIErrorResponse	"Invalid credentials"
//	@Failure		403	{object}	shared.APIErrorResponse	"API key not permitted for this system"
//	@Failure		422	{object}	shared.APIErrorResponse	"Unprocessable entity (system/talkgroup not configured)"
//	@Failure		429	{object}	shared.APIErrorResponse	"Rate limit exceeded"
//	@Failure		500	{object}	shared.APIErrorResponse	"Internal error"
//	@Router			/v1/calls [post]
func (h *Handler) PostCallUploadV1(c *gin.Context) {
	apiKeyID, ok := h.admitUpload(c, "v1", v1Refusal)
	if !ok {
		return
	}
	call, ok := v1Call(c, apiKeyID)
	if !ok {
		return
	}
	res, err := h.ingest.Ingest(c.Request.Context(), call)
	v1Reply(c, call, res, err)
}

// v1Call reads a v1 upload into an ingest.Call, or answers 400 and returns false.
func v1Call(c *gin.Context, apiKeyID int64) (*ingest.Call, bool) {
	startedAt, ok := v1StartedAt(c)
	if !ok {
		return nil, false
	}
	systemID, ok := v1ID(c, "systemId")
	if !ok {
		return nil, false
	}
	talkgroupID, ok := v1ID(c, "talkgroupId")
	if !ok {
		return nil, false
	}
	file, err := c.FormFile("audio")
	if err != nil {
		v1Invalid(c, "audio file is required", map[string]any{"field": "audio"})
		return nil, false
	}
	call := formCall(c, "v1", numberFields{frequency: "frequencyHz", duration: "durationMs", source: "unitId"})
	call.Time, call.SystemID, call.TalkgroupID = startedAt, systemID, talkgroupID
	call.Audio = uploadedAudio{file: file}
	call.APIKeyID = sql.NullInt64{Int64: apiKeyID, Valid: true}
	return call, true
}

// v1StartedAt reads startedAt. A plain integer is refused by name, so a Recorder sending Unix
// seconds learns why instead of guessing.
func v1StartedAt(c *gin.Context) (time.Time, bool) {
	s := c.PostForm("startedAt")
	if s == "" {
		v1Invalid(c, "startedAt is required", map[string]any{"field": "startedAt"})
		return time.Time{}, false
	}
	if _, err := strconv.ParseInt(s, 10, 64); err != nil {
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
		}
	}
	v1Invalid(c, "startedAt must be an RFC 3339 timestamp", map[string]any{"field": "startedAt", "got": s})
	return time.Time{}, false
}

// v1ID reads a required whole-number field.
func v1ID(c *gin.Context, field string) (int64, bool) {
	s := c.PostForm(field)
	if s == "" {
		v1Invalid(c, field+" is required", map[string]any{"field": field})
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		v1Invalid(c, field+" must be an integer", map[string]any{"field": field})
		return 0, false
	}
	return n, true
}

// v1Refusal writes the v1 error envelope.
func v1Refusal(c *gin.Context, e uploadError) {
	shared.WriteAPIError(c, e.status, e.code, e.message, e.details)
}

func v1Invalid(c *gin.Context, message string, details map[string]any) {
	shared.WriteAPIError(c, http.StatusBadRequest, shared.CodeValidationFailed, message, details)
}

// v1Reply answers with what became of the Call.
func v1Reply(c *gin.Context, call *ingest.Call, res ingest.Result, err error) {
	if err != nil {
		slog.Error("upload: ingest failed", "via", "v1", "error", err)
		shared.WriteAPIError(c, http.StatusInternalServerError, shared.CodeInternalError, internalMessage(err), nil)
		return
	}
	system := map[string]any{"systemId": call.SystemID}
	both := map[string]any{"systemId": call.SystemID, "talkgroupId": call.TalkgroupID}
	switch res.Outcome {
	case ingest.Accepted:
		c.JSON(http.StatusOK, gin.H{"id": res.CallID, "message": "Call imported successfully."})
	case ingest.Blacklisted:
		c.JSON(http.StatusOK, gin.H{"status": "blacklisted"})
	case ingest.Forbidden:
		shared.WriteAPIError(c, http.StatusForbidden, shared.CodeForbidden, "API key not permitted for this system", system)
	case ingest.SystemNotFound:
		shared.WriteAPIError(c, http.StatusUnprocessableEntity, shared.CodeSystemNotFound,
			"system is not configured and autoPopulateSystems is disabled", system)
	case ingest.TalkgroupNotFound:
		shared.WriteAPIError(c, http.StatusUnprocessableEntity, shared.CodeTalkgroupNotFound,
			"talkgroup is not configured for this system", both)
	case ingest.Duplicate:
		shared.WriteAPIError(c, http.StatusConflict, shared.CodeDuplicateCall,
			"a call with the same system, talkgroup, and startedAt already exists", both)
	}
}

// PostCallsTestV1 handles POST /api/v1/calls/test — a connectivity check used
// by recorders to validate their upload config without uploading audio.
//
//	@Summary		Connectivity check
//	@Description	Validates the Bearer API key and returns 204 No Content. Used by recorder plugins to verify their upload configuration without uploading audio.
//	@Tags			v1-Calls
//	@Security		BearerAPIKey
//	@Success		204	"OK — credentials valid"
//	@Failure		401	{object}	shared.APIErrorResponse	"Invalid credentials"
//	@Router			/v1/calls/test [post]
func (h *Handler) PostCallsTestV1(c *gin.Context) {
	if _, ok := c.Get("apiKeyID"); !ok {
		shared.WriteAPIError(c, http.StatusUnauthorized, shared.CodeInvalidCredentials, "API key required", nil)
		return
	}
	c.Status(http.StatusNoContent)
}
