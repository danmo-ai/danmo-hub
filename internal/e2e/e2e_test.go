package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/danmo-ai/danmo-hub/internal/auth"
	hubconn "github.com/danmo-ai/danmo-hub/internal/connector"
	"github.com/danmo-ai/danmo-hub/internal/gateway"
	"github.com/danmo-ai/danmo-hub/internal/store"
	"github.com/danmo-ai/danmo-hub/internal/tunnel"
)

func TestHubTunnelSessionsAndSSE(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/sessions" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"s1","title":"demo"}]`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/sessions/") && strings.HasSuffix(r.URL.Path, "/events") && !strings.Contains(r.URL.Path, "poll"):
			w.Header().Set("Content-Type", "text/event-stream")
			fl := w.(http.Flusher)
			for _, ev := range []string{
				`{"seq":1,"type":"turn.started","sessionId":"s1"}`,
				`{"seq":2,"type":"agent.message","sessionId":"s1"}`,
			} {
				_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", ev)
				fl.Flush()
				time.Sleep(10 * time.Millisecond)
			}
		case strings.Contains(r.URL.Path, "/events/poll"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"seq":1,"type":"turn.started"},{"seq":2,"type":"agent.message"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer local.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := hubconn.NewRegistry()
	authSvc := auth.New(st)
	mux := http.NewServeMux()
	mux.Handle("/v1/connector", &hubconn.Handler{Store: st, Registry: reg})
	pair := &gateway.PairHandler{Auth: authSvc}
	mux.HandleFunc("/v1/pair/code", pair.Code)
	mux.HandleFunc("/v1/pair/exchange", pair.Exchange)
	mux.HandleFunc("/v1/pair/revoke", pair.Revoke)
	mux.Handle("/api/", &gateway.Gateway{Auth: authSvc, Registry: reg})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	hubHTTP := "http://" + ln.Addr().String()
	go func() { _ = http.Serve(ln, mux) }()

	deviceID := randomHex(16)
	secret := randomHex(32)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go runMiniPC(t, ctx, "ws://"+ln.Addr().String()+"/v1/connector", local.URL, deviceID, secret)

	waitDevice(t, reg, deviceID, 5*time.Second)

	code := pairCode(t, hubHTTP, deviceID, secret)
	token := exchange(t, hubHTTP, code)

	resp := hubGET(t, hubHTTP, "/api/v1/sessions", token)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Contains(body, []byte(`"s1"`)) {
		t.Fatalf("sessions: %d %s", resp.StatusCode, body)
	}

	resp = hubGET(t, hubHTTP, "/api/v1/sessions/s1/events/poll?since=0", token)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Contains(body, []byte(`"seq":2`)) {
		t.Fatalf("poll: %s", body)
	}

	resp = hubGET(t, hubHTTP, "/api/v1/sessions/s1/events", token)
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		resp.Body.Close()
		t.Fatalf("ct=%s", resp.Header.Get("Content-Type"))
	}
	rd := bufio.NewReader(resp.Body)
	got := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		line, err := rd.ReadString('\n')
		if err != nil {
			break
		}
		if strings.Contains(line, `"seq":2`) {
			got = true
			break
		}
	}
	resp.Body.Close()
	if !got {
		t.Fatal("missing SSE seq 2")
	}

	// revoke
	revoke(t, hubHTTP, deviceID, secret)
	resp = hubGET(t, hubHTTP, "/api/v1/sessions", token)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", resp.StatusCode)
	}
}

func runMiniPC(t *testing.T, ctx context.Context, wsURL, localBase, deviceID, secret string) {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		t.Errorf("dial: %v", err)
		return
	}
	defer conn.Close()

	reg, _ := tunnel.MarshalPayload(tunnel.RegisterPayload{
		DeviceID: deviceID, DeviceSecret: secret, AppVersion: "e2e",
	})
	if err := writeFrame(conn, tunnel.TypeRegister, 0, reg); err != nil {
		t.Errorf("register: %v", err)
		return
	}
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Errorf("register read: %v", err)
		return
	}
	f, err := tunnel.DecodeFrame(bytes.NewReader(data))
	if err != nil || f.Type != tunnel.TypeRegisterOK {
		t.Errorf("want RegisterOK got type=%d err=%v", f.Type, err)
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			return
		}
		fr, err := tunnel.DecodeFrame(bytes.NewReader(data))
		if err != nil {
			return
		}
		switch fr.Type {
		case tunnel.TypeHTTPOpen:
			var open tunnel.HTTPOpenPayload
			_ = tunnel.UnmarshalPayload(fr.Payload, &open)
			// drain body until FIN
			go func(streamID uint32, open tunnel.HTTPOpenPayload) {
				// Wait for body FIN in the main loop is complex; assume next frames are body.
				// For e2e, Hub sends FIN immediately after open — process in-line via channel.
			}(fr.StreamID, open)
			proxyOne(conn, localBase, fr.StreamID, open, conn)
		case tunnel.TypeHTTPBody, tunnel.TypeHeartbeat, tunnel.TypeStreamClose:
		}
	}
}

// proxyOne is intentionally simple: Hub e2e sends HTTPOpen then body FIN before waiting
// for response; we ignore request body and issue the local request immediately after
// a short sleep to allow FIN (handled as no-op in this mini client if already flushed).
func proxyOne(conn *websocket.Conn, localBase string, streamID uint32, open tunnel.HTTPOpenPayload, _ *websocket.Conn) {
	// Small delay so Hub can send request body FIN (mini client doesn't wait on it).
	time.Sleep(5 * time.Millisecond)
	url := strings.TrimRight(localBase, "/") + open.Path
	req, err := http.NewRequest(open.Method, url, nil)
	if err != nil {
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	headers := make([][2]string, 0)
	for k, vals := range resp.Header {
		for _, v := range vals {
			headers = append(headers, [2]string{k, v})
		}
	}
	payload, _ := tunnel.MarshalPayload(tunnel.HTTPRespOpenPayload{Status: resp.StatusCode, Headers: headers})
	_ = writeFrame(conn, tunnel.TypeHTTPRespOpen, streamID, payload)
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			_ = writeFrame(conn, tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(buf[:n], false))
		}
		if err != nil {
			_ = writeFrame(conn, tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(nil, true))
			closePayload, _ := tunnel.MarshalPayload(tunnel.StreamClosePayload{Code: 0, Reason: "ok"})
			_ = writeFrame(conn, tunnel.TypeStreamClose, streamID, closePayload)
			return
		}
	}
}

func writeFrame(conn *websocket.Conn, typ uint8, streamID uint32, payload []byte) error {
	var buf bytes.Buffer
	if err := tunnel.EncodeFrame(&buf, typ, streamID, payload); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
}

func waitDevice(t *testing.T, reg *hubconn.Registry, id string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if reg.Get(id) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("device %s not online", id)
}

func pairCode(t *testing.T, hub, id, secret string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"device_id": id, "device_secret": secret})
	resp, err := http.Post(hub+"/v1/pair/code", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code == "" {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("pair code: %s %s", resp.Status, b)
	}
	return out.Code
}

func exchange(t *testing.T, hub, code string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"code": code})
	resp, err := http.Post(hub+"/v1/pair/exchange", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Token == "" {
		t.Fatal("empty token")
	}
	return out.Token
}

func revoke(t *testing.T, hub, id, secret string) {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"device_id": id, "device_secret": secret})
	resp, err := http.Post(hub+"/v1/pair/revoke", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("revoke: %s", resp.Status)
	}
}

func hubGET(t *testing.T, hub, path, token string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, hub+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
