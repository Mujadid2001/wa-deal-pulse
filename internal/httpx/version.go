package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

var Version = "dev"

func versionHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"version": Version, "commit": Version})
}
