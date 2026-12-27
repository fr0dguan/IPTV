package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
)

// The browser sees the public origin. fnOS or a reverse proxy can rewrite
// the scheme, hostname and port before forwarding the request to this service.
// Never take X-Forwarded-* as proof of origin.
var proofKey = []byte(random())

const proofCookie = "laniptv_guard"

func signProof(nonce string) string {
	mac := hmac.New(sha256.New, proofKey)
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}
func sameSiteRequest(r *http.Request) bool {
	values := r.Header.Values("Sec-Fetch-Site")
	return len(values) == 0 || (len(values) == 1 && values[0] == "same-origin")
}
func issueProof(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(proofCookie)
	if err != nil || len(cookie.Value) != 48 {
		cookie = &http.Cookie{Name: proofCookie, Value: random(), Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode}
		http.SetCookie(w, cookie)
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	send(w, map[string]string{"proof": signProof(cookie.Value)})
}
func validPost(r *http.Request) bool {
	// A browser-supplied same-origin assertion and a non-simple request
	// header work even with a TLS-terminating gateway and a rewritten Host.
	if !sameSiteRequest(r) {
		return false
	}
	if r.Header.Get("X-LanIPTV") == "1" {
		if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
			return true
		}
		// Preserve direct LAN clients that do not send Fetch Metadata.
		origin := r.Header.Get("Origin")
		if len(r.Header.Values("Origin")) <= 1 && (origin == "" || strings.EqualFold(origin, "http://"+r.Host) || strings.EqualFold(origin, "https://"+r.Host)) {
			return true
		}
	}
	// For proxies that remove Fetch Metadata or application headers, require
	// an unreadable-by-other-origins signed proof linked to an HttpOnly cookie.
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		return false
	}
	cookie, err := r.Cookie(proofCookie)
	if err != nil || len(cookie.Value) != 48 {
		return false
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var envelope struct {
		Proof string `json:"_proof"`
	}
	return json.Unmarshal(raw, &envelope) == nil && hmac.Equal([]byte(signProof(cookie.Value)), []byte(envelope.Proof))
}
