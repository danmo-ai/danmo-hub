package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/danmo-ai/danmo-hub/internal/auth"
	"github.com/danmo-ai/danmo-hub/internal/connector"
	"github.com/danmo-ai/danmo-hub/internal/store"
)

func TestGatewayAcceptsAccessTokenQuery(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	deviceID := "dev1"
	secret := "sec1"
	if err := st.UpsertDevice(deviceID, secret, "test"); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(st)
	code, _, err := authSvc.IssuePairingCode(deviceID, secret)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := authSvc.Exchange(code)
	if err != nil {
		t.Fatal(err)
	}

	reg := connector.NewRegistry()
	// No online session → expect device_offline after auth succeeds.
	gw := &Gateway{Auth: authSvc, Registry: reg}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions?access_token="+token, nil)
	gw.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	_ = json.NewDecoder(io.NopCloser(rec.Body)).Decode(&body)
	if body["error"] != "device_offline" {
		t.Fatalf("body=%v", body)
	}
}
