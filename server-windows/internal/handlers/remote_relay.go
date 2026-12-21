package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

const (
	remoteJoinTimeout     = time.Minute
	remoteSessionTimeout  = 30 * time.Minute
	remoteWriteTimeout    = 15 * time.Second
	remoteMaxMessageBytes = 2 << 20
)

type remoteSession struct {
	invitation string
	claimed    bool
	mu         sync.Mutex
	agent      chan *websocket.Conn
	done       chan struct{}
}

type remoteRelay struct {
	sessions  sync.Map
	upgrader  websocket.Upgrader
	action    string
	agentPath string
	textOnly  bool
	waitError string
}

func newRemoteRelay(action, agentPath, waitError string, textOnly bool) *remoteRelay {
	return &remoteRelay{
		action: action, agentPath: agentPath, waitError: waitError, textOnly: textOnly,
		upgrader: websocket.Upgrader{HandshakeTimeout: remoteWriteTimeout, ReadBufferSize: 4096, WriteBufferSize: 4096},
	}
}

func (r *remoteRelay) handleAdmin(c *gin.Context, hardwareID string) {
	if hardwareID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing device ID"})
		return
	}
	session := &remoteSession{invitation: rand.Text(), agent: make(chan *websocket.Conn), done: make(chan struct{})}
	if _, loaded := r.sessions.LoadOrStore(hardwareID, session); loaded {
		c.JSON(http.StatusConflict, gin.H{"error": "a remote session is already active for this device"})
		return
	}
	defer r.sessions.CompareAndDelete(hardwareID, session)
	defer close(session.done)

	operator, err := r.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer operator.Close()
	operator.SetReadLimit(remoteMaxMessageBytes)

	if err := r.enqueue(hardwareID, session.invitation); err != nil {
		log.Printf("[remote session] enqueue failed: device=%q action=%q: %v", hardwareID, r.action, err)
		_ = operator.SetWriteDeadline(time.Now().Add(remoteWriteTimeout))
		_ = operator.WriteMessage(websocket.TextMessage, []byte(r.waitError))
		return
	}

	timer := time.NewTimer(remoteJoinTimeout)
	defer timer.Stop()
	select {
	case agent := <-session.agent:
		defer agent.Close()
		if user, ok := middleware.CurrentUser(c); ok {
			log.Printf("[remote session] started: operator=%d device=%q action=%q", user.ID, hardwareID, r.action)
			defer log.Printf("[remote session] closed: operator=%d device=%q action=%q", user.ID, hardwareID, r.action)
		}
		r.bridge(operator, agent)
	case <-timer.C:
		_ = operator.SetWriteDeadline(time.Now().Add(remoteWriteTimeout))
		_ = operator.WriteMessage(websocket.TextMessage, []byte(r.waitError))
	}
}

func (r *remoteRelay) handleAgent(c *gin.Context) {
	device, ok := middleware.ValidatedDevice(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing authenticated device"})
		return
	}
	value, ok := r.sessions.Load(device.HardwareID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "no pending remote session for this device"})
		return
	}
	session := value.(*remoteSession)
	invitation := strings.TrimSpace(c.Query("sessionID"))
	if subtle.ConstantTimeCompare([]byte(invitation), []byte(session.invitation)) != 1 {
		c.JSON(http.StatusForbidden, gin.H{"error": "invalid remote session invitation"})
		return
	}

	session.mu.Lock()
	if session.claimed {
		session.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{"error": "remote session already claimed"})
		return
	}
	agent, err := r.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err == nil {
		session.claimed = true
	}
	session.mu.Unlock()
	if err != nil {
		return
	}
	agent.SetReadLimit(remoteMaxMessageBytes)
	select {
	case session.agent <- agent:
		<-session.done
	case <-session.done:
		_ = agent.Close()
	}
}

func (r *remoteRelay) bridge(operator, agent *websocket.Conn) {
	deadline := time.Now().Add(remoteSessionTimeout)
	_ = operator.SetReadDeadline(deadline)
	_ = agent.SetReadDeadline(deadline)

	var pumps sync.WaitGroup
	pumps.Add(1)
	go func() {
		defer pumps.Done()
		r.pump(operator, agent)
	}()
	r.pump(agent, operator)
	pumps.Wait()
}

func (r *remoteRelay) pump(src, dst *websocket.Conn) {
	defer src.Close()
	defer dst.Close()
	for {
		messageType, data, err := src.ReadMessage()
		if err != nil {
			return
		}
		if r.textOnly && messageType != websocket.TextMessage {
			continue
		}
		if err := dst.SetWriteDeadline(time.Now().Add(remoteWriteTimeout)); err != nil {
			return
		}
		if err := dst.WriteMessage(messageType, data); err != nil {
			return
		}
	}
}

func (r *remoteRelay) enqueue(hardwareID, invitation string) error {
	if db.DB == nil {
		return nil
	}
	payload, err := json.Marshal(map[string]string{"sessionID": invitation, "path": r.agentPath})
	if err != nil {
		return err
	}
	return db.DB.Create(&models.WindowsDeviceCommand{
		HardwareID: hardwareID, Action: r.action, Payload: payload, Status: models.CommandStatusPending,
	}).Error
}
