package imports

import (
	"net/http"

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
	target, file, ok := h.importForm(c)
	if !ok {
		return
	}
	defer file.Close()
	_, rows, problems, err := admin.ParseTalkgroupCSV(file)
	if err != nil {
		writeParseError(c, err)
		return
	}
	res, err := h.ops.ImportTalkgroups(c.Request.Context(), admin.TalkgroupImport{ImportTarget: target, Rows: rows}, caller(c))
	if err != nil {
		writeImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, importReply(res, len(problems)))
}
