package api

import (
	"net/http"

	"ssh-proxy/internal/proxy"

	"github.com/gin-gonic/gin"
)

// HandleGetConnections returns all active + recent connections.
func HandleGetConnections(c *gin.Context) {
	conns := proxy.GetTracker().All()
	if conns == nil {
		conns = []proxy.ConnectionRecord{}
	}
	c.JSON(http.StatusOK, conns)
}

// HandleGetConnection returns details for a single connection.
func HandleGetConnection(c *gin.Context) {
	id := c.Param("id")
	rec := proxy.GetTracker().Get(id)
	if rec == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "connection not found"})
		return
	}
	c.JSON(http.StatusOK, rec)
}
