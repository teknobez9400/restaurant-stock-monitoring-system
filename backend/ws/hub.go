package ws

import (
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

type Hub struct {
	mu      sync.Mutex
	clients map[*websocket.Conn]bool
}

func NewHub() *Hub { return &Hub{clients: map[*websocket.Conn]bool{}} }
func (h *Hub) Add(c *websocket.Conn) {
	h.mu.Lock(); defer h.mu.Unlock(); h.clients[c] = true
}
func (h *Hub) Remove(c *websocket.Conn) {
	h.mu.Lock(); defer h.mu.Unlock(); delete(h.clients, c)
}
func (h *Hub) Broadcast(v interface{}) {
	h.mu.Lock(); defer h.mu.Unlock()
	for c := range h.clients {
		if err := c.WriteJSON(v); err != nil {
			c.Close(); delete(h.clients, c)
		}
	}
}

var (
	upgraderOnce sync.Once
	upgraderInst websocket.Upgrader
)

func Upgrader() websocket.Upgrader {
	upgraderOnce.Do(func() {
		allowed := map[string]bool{}
		raw := os.Getenv("ALLOWED_ORIGINS")
		if raw == "" { raw = "http://localhost:8080" }
		for _, a := range strings.Split(raw, ",") {
			allowed[strings.TrimSpace(a)] = true
		}
		upgraderInst = websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return allowed[r.Header.Get("Origin")]
			},
		}
	})
	return upgraderInst
}