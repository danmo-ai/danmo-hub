package tlsutil

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"strings"

	"golang.org/x/crypto/acme/autocert"
)

// ListenAndServe starts the Hub HTTP server with TLS (required unless HUB_DEV_HTTP=1).
func ListenAndServe(addr string, handler http.Handler) error {
	certFile := strings.TrimSpace(os.Getenv("TLS_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("TLS_KEY_FILE"))
	acmeDomain := strings.TrimSpace(os.Getenv("ACME_DOMAIN"))
	acmeEmail := strings.TrimSpace(os.Getenv("ACME_EMAIL"))
	devHTTP := os.Getenv("HUB_DEV_HTTP") == "1"

	srv := &http.Server{Addr: addr, Handler: handler}

	switch {
	case certFile != "" && keyFile != "":
		return srv.ListenAndServeTLS(certFile, keyFile)
	case acmeDomain != "":
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(strings.Split(acmeDomain, ",")...),
			Email:      acmeEmail,
			Cache:      autocert.DirCache(envOr("ACME_CACHE_DIR", "acme-cache")),
		}
		srv.TLSConfig = &tls.Config{GetCertificate: m.GetCertificate, MinVersion: tls.VersionTLS12}
		// ACME HTTP-01 on :80 when using autocert helper.
		go func() { _ = http.ListenAndServe(":80", m.HTTPHandler(nil)) }()
		return srv.ListenAndServeTLS("", "")
	case devHTTP:
		return srv.ListenAndServe()
	default:
		return fmt.Errorf("TLS required: set TLS_CERT_FILE+TLS_KEY_FILE, or ACME_DOMAIN, or HUB_DEV_HTTP=1 for local plaintext")
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
