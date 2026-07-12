package api

import (
	"net/http"

	"ssh-proxy/internal/proxy"

	"github.com/gin-gonic/gin"
)

// HandleGetConnections returns all active + recent connections.
func HandleGetConnections(c *gin.Context) {
	scope := c.DefaultQuery("scope", "all")
	var conns []proxy.ConnectionRecord
	if scope == "active" {
		conns = proxy.GetTracker().Active()
	} else {
		conns = proxy.GetTracker().All()
	}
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

// HandleTrafficSamples returns recent aggregate traffic samples for charts.
func HandleTrafficSamples(c *gin.Context) {
	samples := proxy.GetTracker().TrafficSamples()
	if samples == nil {
		samples = []proxy.TrafficSample{}
	}
	c.JSON(http.StatusOK, samples)
}
