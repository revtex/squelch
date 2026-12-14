// Package imports provides the admin CSV import endpoints
// (talkgroups, units, groups, tags).
package imports

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/db"
	"github.com/revtex/squelch/internal/handler/shared"
)

// AdminBroadcaster is the subset of ws.Hub used to broadcast admin events.
type AdminBroadcaster interface {
	BroadcastAdminEvent(event string, payload any)
}

// Handler serves the admin CSV import endpoints.
type Handler struct {
	queries *db.Queries
	hub     AdminBroadcaster
	ops     *admin.Operations // the talkgroup and unit imports, shared with the import wizard
}

// New constructs an imports Handler. ops applies talkgroup and unit imports.
func New(queries *db.Queries, hub AdminBroadcaster, ops *admin.Operations) *Handler {
	return &Handler{queries: queries, hub: hub, ops: ops}
}

// importLabelOnly is the shared core for groups and tags.
func (h *Handler) importLabelOnly(c *gin.Context, kind string,
	getByLabel func(ctx context.Context, label string) (int64, bool, error),
	create func(ctx context.Context, label string) error,
) {
	ctx := c.Request.Context()

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	labelCol := 0
	headerSeen := false

	var inserted, skipped, failed int

	processRow := func(record []string) {
		if labelCol >= len(record) {
			failed++
			return
		}
		label := strings.TrimSpace(record[labelCol])
		if label == "" {
			failed++
			return
		}
		if _, ok, gerr := getByLabel(ctx, label); gerr != nil {
			slog.Warn(kind+" import: lookup failed", "label", label, "error", gerr)
			failed++
			return
		} else if ok {
			skipped++
			return
		}
		if cerr := create(ctx, label); cerr != nil {
			slog.Warn(kind+" import: create failed", "label", label, "error", cerr)
			failed++
			return
		}
		inserted++
	}

	for {
		if inserted+skipped >= shared.MaxImportRows {
			slog.Warn("CSV import row limit reached", "limit", shared.MaxImportRows)
			break
		}
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid CSV format"})
			return
		}
		if len(record) == 0 || (len(record) == 1 && strings.TrimSpace(record[0]) == "") {
			continue
		}

		if !headerSeen {
			headerSeen = true
			first := strings.ToLower(strings.TrimSpace(record[0]))
			if first == "label" || first == "name" || first == "tag" || first == "group" {
				for i, raw := range record {
					col := strings.ToLower(strings.TrimSpace(raw))
					if col == "label" || col == "name" || col == "tag" || col == "group" {
						labelCol = i
						break
					}
				}
				continue
			}
		}

		processRow(record)
	}

	if inserted == 0 && skipped == 0 && failed == 0 {
		slog.Warn(kind + " import: file is empty")
		c.JSON(http.StatusOK, gin.H{
			"inserted": 0, "skipped": 0, "failed": 0,
			"message": "file is empty",
		})
		return
	}

	slog.Info(kind+" imported", "inserted", inserted, "skipped", skipped, "failed", failed)
	if h.hub != nil {
		h.hub.BroadcastAdminEvent(kind+".updated", nil)
	}
	c.JSON(http.StatusOK, gin.H{
		"inserted": inserted,
		"skipped":  skipped,
		"failed":   failed,
	})
}

// ImportGroups handles POST /api/admin/import/groups.
//
//	@Summary		Import groups from CSV
//	@Description	Accepts a multipart CSV file with a single 'label' column (header optional). Existing labels are skipped; new labels are inserted.
//	@Tags			Admin,v1-Admin
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV file"
//	@Success		200		{object}	object	"inserted, skipped, failed counts"
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/import/groups [post]
//	@Router			/v1/admin/import/groups [post]
func (h *Handler) ImportGroups(c *gin.Context) {
	h.importLabelOnly(c, "groups",
		func(ctx context.Context, label string) (int64, bool, error) {
			g, err := h.queries.GetGroupByLabel(ctx, label)
			if errors.Is(err, sql.ErrNoRows) {
				return 0, false, nil
			}
			if err != nil {
				return 0, false, err
			}
			return g.ID, true, nil
		},
		func(ctx context.Context, label string) error {
			_, err := h.queries.CreateGroup(ctx, label)
			return err
		},
	)
}

// ImportTags handles POST /api/admin/import/tags.
//
//	@Summary		Import tags from CSV
//	@Description	Accepts a multipart CSV file with a single 'label' column (header optional). Existing labels are skipped; new labels are inserted.
//	@Tags			Admin,v1-Admin
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV file"
//	@Success		200		{object}	object	"inserted, skipped, failed counts"
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/import/tags [post]
//	@Router			/v1/admin/import/tags [post]
func (h *Handler) ImportTags(c *gin.Context) {
	h.importLabelOnly(c, "tags",
		func(ctx context.Context, label string) (int64, bool, error) {
			t, err := h.queries.GetTagByLabel(ctx, label)
			if errors.Is(err, sql.ErrNoRows) {
				return 0, false, nil
			}
			if err != nil {
				return 0, false, err
			}
			return t.ID, true, nil
		},
		func(ctx context.Context, label string) error {
			_, err := h.queries.CreateTag(ctx, label)
			return err
		},
	)
}
