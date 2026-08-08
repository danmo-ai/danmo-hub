package connector

import (
	"bytes"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/danmo-ai/danmo-hub/internal/store"
	"github.com/danmo-ai/danmo-hub/internal/tunnel"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Handler struct {
	Store    *store.Store
	Registry *Registry
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[hub] upgrade: %v", err)
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return
	}
	f, err := tunnel.DecodeFrame(bytes.NewReader(data))
	if err != nil || f.Type != tunnel.TypeRegister {
		_ = writeErr(conn, "bad_register", "expected Register")
		_ = conn.Close()
		return
	}
	var reg tunnel.RegisterPayload
	if err := tunnel.UnmarshalPayload(f.Payload, &reg); err != nil || reg.DeviceID == "" || reg.DeviceSecret == "" {
		_ = writeErr(conn, "bad_register", "invalid payload")
		_ = conn.Close()
		return
	}
	if err := h.Store.RegisterOrAuth(reg.DeviceID, reg.DeviceSecret, reg.AppVersion); err != nil {
		_ = writeErr(conn, "unauthorized", err.Error())
		_ = conn.Close()
		return
	}
	ok, _ := tunnel.MarshalPayload(tunnel.RegisterOKPayload{ServerTimeUnix: time.Now().Unix()})
	if err := writeFrame(conn, tunnel.TypeRegisterOK, 0, ok); err != nil {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	sess := NewSession(reg.DeviceID, conn, h.Registry)
	h.Registry.Put(reg.DeviceID, sess)
	log.Printf("[hub] device online: %s (app=%s)", reg.DeviceID, reg.AppVersion)
	sess.Run(r.Context())
	log.Printf("[hub] device offline: %s", reg.DeviceID)
}

func writeErr(conn *websocket.Conn, code, msg string) error {
	payload, _ := tunnel.MarshalPayload(tunnel.ErrorPayload{Code: code, Message: msg})
	return writeFrame(conn, tunnel.TypeError, 0, payload)
}

func writeFrame(conn *websocket.Conn, typ uint8, streamID uint32, payload []byte) error {
	var buf bytes.Buffer
	if err := tunnel.EncodeFrame(&buf, typ, streamID, payload); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
}
