package gateway

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/danmo-ai/danmo-hub/internal/auth"
	"github.com/danmo-ai/danmo-hub/internal/connector"
)

type Gateway struct {
	Auth     *auth.Service
	Registry *connector.Registry
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := bearer(r.Header.Get("Authorization"))
	if token == "" {
		// EventSource cannot set Authorization; mobile web may use query token.
		token = strings.TrimSpace(r.URL.Query().Get("access_token"))
	}
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	deviceID, ok, err := g.Auth.DeviceForToken(token)
	if err != nil || !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	sess := g.Registry.Get(deviceID)
	if sess == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "device_offline"})
		return
	}

	// Strip hop-by-hop; keep Authorization out of the PC local API (open loopback).
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	outReq.URL.Scheme = "http"
	outReq.URL.Host = "loopback"
	outReq.Header.Del("Authorization")
	if q := outReq.URL.Query(); q.Has("access_token") {
		q.Del("access_token")
		outReq.URL.RawQuery = q.Encode()
	}

	resp, err := sess.RoundTrip(r.Context(), outReq)
	if err != nil {
		if strings.Contains(err.Error(), "device_offline") {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "device_offline"})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	buf := make([]byte, 32*1024)
	flusher, canFlush := w.(http.Flusher)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

type PairHandler struct {
	Auth *auth.Service
}

func (h *PairHandler) Code(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID     string `json:"device_id"`
		DeviceSecret string `json:"device_secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_json"})
		return
	}
	code, exp, err := h.Auth.IssuePairingCode(req.DeviceID, req.DeviceSecret)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expires_in": exp})
}

func (h *PairHandler) Exchange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Code) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code required"})
		return
	}
	token, deviceID, err := h.Auth.Exchange(strings.TrimSpace(req.Code))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token, "device_id": deviceID})
}

func (h *PairHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID     string `json:"device_id"`
		DeviceSecret string `json:"device_secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_json"})
		return
	}
	if err := h.Auth.Revoke(req.DeviceID, req.DeviceSecret); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func bearer(h string) string {
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
