// Package imports provides the admin CSV import endpoints
// (talkgroups, units, groups, tags).
package imports

import (
	"github.com/revtex/squelch/internal/admin"
	"github.com/revtex/squelch/internal/db"
)

// Handler serves the admin CSV import endpoints.
type Handler struct {
	queries *db.Queries
	ops     *admin.Operations // the imports, shared with the import wizard
}

// New constructs an imports Handler. ops applies the imports.
func New(queries *db.Queries, ops *admin.Operations) *Handler {
	return &Handler{queries: queries, ops: ops}
}
