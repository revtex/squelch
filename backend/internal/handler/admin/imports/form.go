package imports

import (
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/admin"
)

// importForm reads a talkgroup or unit import's form: the System, the mode and the file. It
// answers a bad request itself and reports false.
func (h *Handler) importForm(c *gin.Context) (admin.ImportTarget, multipart.File, bool) {
	target, ok := h.importTarget(c)
	if !ok {
		return target, nil, false
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return target, nil, false
	}
	return target, file, true
}

// importTarget reads the system and mode, refusing the request when either is bad.
func (h *Handler) importTarget(c *gin.Context) (admin.ImportTarget, bool) {
	var target admin.ImportTarget
	raw := c.PostForm("system_id")
	if raw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "system_id is required"})
		return target, false
	}
	var err error
	if target.SystemID, err = strconv.ParseInt(raw, 10, 64); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid system_id"})
		return target, false
	}
	if _, err := h.queries.GetSystem(c.Request.Context(), target.SystemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "system not found"})
		return target, false
	}
	target.Mode = c.DefaultPostForm("mode", admin.ImportOverwrite)
	if target.Mode != admin.ImportOverwrite && target.Mode != admin.ImportSkip {
		c.JSON(http.StatusBadRequest, gin.H{"error": "mode must be 'overwrite' or 'skip'"})
		return target, false
	}
	return target, true
}

// caller is the signed-in admin's user ID.
func caller(c *gin.Context) int64 {
	v, _ := c.Get("userID")
	uid, _ := v.(int64)
	return uid
}

// writeParseError answers a file the parser refused: an empty file is a 200 that imported
// nothing, anything else a 400 saying why.
func writeParseError(c *gin.Context, err error) {
	if errors.Is(err, admin.ErrEmptyImport) {
		c.JSON(http.StatusOK, gin.H{"inserted": 0, "updated": 0, "skipped": 0, "failed": 0, "message": "file is empty"})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

func writeImportError(c *gin.Context, err error) {
	var ue admin.UserError
	if errors.As(err, &ue) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
}

// importReply is an applied import's counts; failed is the rows the parser couldn't read.
func importReply(res admin.ImportResult, failed int) gin.H {
	return gin.H{"inserted": res.Created, "updated": res.Updated, "skipped": res.Unchanged, "failed": failed}
}
