package imports

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/admin"
)

// ImportGroups handles POST /api/admin/import/groups.
//
//	@Summary		Import groups from CSV
//	@Description	Accepts a multipart CSV file of group labels, read and applied exactly as the import wizard does: the column headed label, name, group or tag, or the first column of a file without a header. Labels are matched without regard to case: existing ones are skipped, new ones created. Blank labels and labels over 64 characters are counted as failed.
//	@Tags			Admin,v1-Admin
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV file"
//	@Success		200		{object}	object	"inserted, skipped and failed counts"
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/import/groups [post]
//	@Router			/v1/admin/import/groups [post]
func (h *Handler) ImportGroups(c *gin.Context) {
	importLabels(c, h.ops.ImportGroups)
}

// ImportTags handles POST /api/admin/import/tags.
//
//	@Summary		Import tags from CSV
//	@Description	Accepts a multipart CSV file of tag labels, read and applied exactly as the import wizard does: the column headed label, name, group or tag, or the first column of a file without a header. Labels are matched without regard to case: existing ones are skipped, new ones created. Blank labels and labels over 64 characters are counted as failed.
//	@Tags			Admin,v1-Admin
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV file"
//	@Success		200		{object}	object	"inserted, skipped and failed counts"
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/import/tags [post]
//	@Router			/v1/admin/import/tags [post]
func (h *Handler) ImportTags(c *gin.Context) {
	importLabels(c, h.ops.ImportTags)
}

// labelApply is admin.Operations.ImportGroups or ImportTags.
type labelApply func(ctx context.Context, labels []string, callerID int64) (admin.ImportResult, error)

func importLabels(c *gin.Context, apply labelApply) {
	labels, failed, ok := readLabelFile(c)
	if !ok {
		return
	}
	res := admin.ImportResult{}
	if len(labels) > 0 {
		var err error
		if res, err = apply(c.Request.Context(), labels, caller(c)); err != nil {
			writeImportError(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"inserted": res.Created, "skipped": res.Unchanged, "failed": failed})
}

// readLabelFile reads the uploaded file's labels and how many rows failed. It answers a
// missing, unreadable or empty file itself and reports false.
func readLabelFile(c *gin.Context) (labels []string, failed int, ok bool) {
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return nil, 0, false
	}
	defer file.Close()
	rows, problems, err := admin.ParseLabelCSV(file)
	switch {
	case errors.Is(err, admin.ErrEmptyImport) || (err == nil && len(rows) == 0 && len(problems) == 0):
		c.JSON(http.StatusOK, gin.H{"inserted": 0, "skipped": 0, "failed": 0, "message": "file is empty"})
		return nil, 0, false
	case err != nil:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return nil, 0, false
	}
	for _, r := range rows {
		labels = append(labels, r.Label)
	}
	return labels, len(problems), true
}
