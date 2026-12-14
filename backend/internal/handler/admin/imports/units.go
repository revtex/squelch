package imports

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/admin"
)

// ImportUnits handles POST /api/admin/import/units.
//
//	@Summary      Import units from CSV
//	@Description  Accepts a multipart CSV file with unit data and a system_id form field, read and applied exactly as the import wizard does. Columns: unit_id, label, order (radio_id, dec or id for the unit, alpha_tag or name for the label, priority for the order are read too; a file without a header is read in that order, and a Squelch export's system column is ignored). mode=overwrite (default) replaces the label and order of existing units with the file's, leaving those whose cells are blank as they are; mode=skip leaves existing units unchanged. Of rows for the same unit the first wins. Rows whose unit ID is missing, not a number or negative are counted as failed.
//	@Tags         Admin,v1-Admin
//	@Accept       multipart/form-data
//	@Produce      json
//	@Param        system_id  formData  int     true   "System ID to import units into"
//	@Param        file       formData  file    true   "CSV file"
//	@Param        mode       formData  string  false  "Duplicate handling: overwrite (default) or skip"
//	@Success      200  {object}  object  "inserted, updated, skipped (unchanged) and failed counts"
//	@Failure      400  {object}  shared.ErrorResponse
//	@Failure      500  {object}  shared.ErrorResponse
//	@Security     BearerAuth
//	@Router       /admin/import/units [post]
//	@Router       /v1/admin/import/units [post]
func (h *Handler) ImportUnits(c *gin.Context) {
	target, file, ok := h.importForm(c)
	if !ok {
		return
	}
	defer file.Close()
	rows, problems, err := admin.ParseUnitCSV(file)
	if err != nil {
		writeParseError(c, err)
		return
	}
	res, err := h.ops.ImportUnits(c.Request.Context(), admin.UnitImport{ImportTarget: target, Rows: rows}, caller(c))
	if err != nil {
		writeImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, importReply(res, len(problems)))
}
