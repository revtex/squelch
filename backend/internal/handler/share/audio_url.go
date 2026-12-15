package share

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// sharedAudioURL is where a shared Call's audio is fetched. A request on
// /api/v1 gets the v1 address; one on the deprecated /api surface keeps the
// address it has always had, so older clients see no change.
func sharedAudioURL(c *gin.Context, token string) string {
	base := "/api/shared/"
	if strings.HasPrefix(c.FullPath(), "/api/v1/") {
		base = "/api/v1/shared/"
	}
	return base + url.PathEscape(token) + "/audio"
}
