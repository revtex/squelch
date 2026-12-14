package imports

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/admin"
)

// ImportTalkgroups handles POST /api/admin/import/talkgroups.
//
//	@Summary      Import talkgroups from CSV
//	@Description  Accepts a multipart CSV file with talkgroup data and a system_id form field, read and applied exactly as the import wizard does. Supports Squelch format (talkgroup_id, label, name, tag, group, frequency, led, order; a file without a header is read in that order), rdio-scanner format (dec, hex, alpha_tag, description, tag, group, priority) and RadioReference format (Decimal, Alpha Tag, Description, Tag, Category; Category becomes the group, and a frequency in MHz is read as MHz). Group and tag names are matched without regard to case and created when missing. mode=overwrite (default) replaces every field the file has on existing talkgroups, leaving fields whose cells are blank as they are; mode=skip leaves existing talkgroups unchanged. Of rows for the same talkgroup the first wins. Rows that can't be read, an LED colour the scanner doesn't show among them, are counted as failed.
//	@Tags         Admin,v1-Admin
//	@Accept       multipart/form-data
//	@Produce      json
//	@Param        system_id  formData  int     true   "System ID to import talkgroups into"
//	@Param        file       formData  file    true   "CSV file"
//	@Param        mode       formData  string  false  "Duplicate handling: overwrite (default) or skip"
//	@Success      200  {object}  object  "inserted, updated, skipped (unchanged) and failed counts"
//	@Failure      400  {object}  shared.ErrorResponse
//	@Failure      500  {object}  shared.ErrorResponse
//	@Security     BearerAuth
//	@Router       /admin/import/talkgroups [post]
//	@Router       /v1/admin/import/talkgroups [post]
func (h *Handler) ImportTalkgroups(c *gin.Context) {
	imp, ok := h.talkgroupImportForm(c)
	if !ok {
		return
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()
	_, rows, problems, err := admin.ParseTalkgroupCSV(file)
	if err != nil {
		writeParseError(c, err)
		return
	}
	imp.Rows = rows
	callerID, _ := c.Get("userID")
	uid, _ := callerID.(int64)
	res, err := h.ops.ImportTalkgroups(c.Request.Context(), imp, uid)
	if err != nil {
		writeImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"inserted": res.Created, "updated": res.Updated,
		"skipped": res.Unchanged, "failed": len(problems)})
}

// talkgroupImportForm reads the system and mode, refusing the request when either is bad.
func (h *Handler) talkgroupImportForm(c *gin.Context) (admin.TalkgroupImport, bool) {
	var imp admin.TalkgroupImport
	raw := c.PostForm("system_id")
	if raw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "system_id is required"})
		return imp, false
	}
	var err error
	if imp.SystemID, err = strconv.ParseInt(raw, 10, 64); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid system_id"})
		return imp, false
	}
	if _, err := h.queries.GetSystem(c.Request.Context(), imp.SystemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "system not found"})
		return imp, false
	}
	imp.Mode = c.DefaultPostForm("mode", admin.ImportOverwrite)
	if imp.Mode != admin.ImportOverwrite && imp.Mode != admin.ImportSkip {
		c.JSON(http.StatusBadRequest, gin.H{"error": "mode must be 'overwrite' or 'skip'"})
		return imp, false
	}
	return imp, true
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
