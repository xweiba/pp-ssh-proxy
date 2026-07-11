package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for local app
	},
}

// WSHandler pushes real-time proxy status updates to connected clients.
type WSHandler struct {
	Manager *manager.ProxyManager
}

// HandleWS upgrades the connection and starts pushing status updates.
func (h *WSHandler) HandleWS(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[ws] upgrade error: %v", err)
		return
	}
	defer conn.Close()

	log.Printf("[ws] client connected")

	// Push status updates every 2 seconds
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// Send initial status immediately
	_ = sendStatus(conn, h.Manager.AllStatuses(cfg))

	for range ticker.C {
		if err := sendStatus(conn, h.Manager.AllStatuses(cfg)); err != nil {
			log.Printf("[ws] send error: %v", err)
			return
		}
	}
}

func sendStatus(conn *websocket.Conn, statuses []models.ProxyStatus) error {
	data, err := json.Marshal(statuses)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, data)
}
