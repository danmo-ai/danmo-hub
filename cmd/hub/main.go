package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/danmo-ai/danmo-hub/internal/auth"
	"github.com/danmo-ai/danmo-hub/internal/connector"
	"github.com/danmo-ai/danmo-hub/internal/gateway"
	"github.com/danmo-ai/danmo-hub/internal/store"
	"github.com/danmo-ai/danmo-hub/internal/tlsutil"
	"github.com/danmo-ai/danmo-hub/internal/version"
	"github.com/danmo-ai/danmo-hub/web"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.String())
		return
	}

	addr := envOr("HUB_ADDR", ":8443")
	dbPath := envOr("HUB_DB", filepath.Join(os.TempDir(), "danmo-hub.db"))

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	reg := connector.NewRegistry()
	authSvc := auth.New(st)
	connH := &connector.Handler{Store: st, Registry: reg}
	pair := &gateway.PairHandler{Auth: authSvc}
	gw := &gateway.Gateway{Auth: authSvc, Registry: reg}

	mux := http.NewServeMux()
	mux.Handle("/v1/connector", connH)
	mux.HandleFunc("/v1/pair/code", method(http.MethodPost, pair.Code))
	mux.HandleFunc("/v1/pair/exchange", method(http.MethodPost, pair.Exchange))
	mux.HandleFunc("/v1/pair/revoke", method(http.MethodPost, pair.Revoke))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/api/", gw)
	// Built-in mobile web (Android / iOS browsers). Keep after API routes.
	mux.Handle("/", web.Handler())

	mode := "tls"
	if os.Getenv("HUB_DEV_HTTP") == "1" {
		mode = "dev-http"
	} else if strings.TrimSpace(os.Getenv("ACME_DOMAIN")) != "" {
		mode = "acme-tls"
	}
	log.Printf("danmo-hub %s listening on %s (%s) db=%s", version.String(), addr, mode, dbPath)
	if err := tlsutil.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func method(m string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != m {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
