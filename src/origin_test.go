package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReverseProxyOrigin(t *testing.T) {
	for _, c := range []struct {
		name, origin, fetch, header string
		allow                       bool
	}{
		{"direct", "http://nas:18787", "", "1", true},
		{"https", "https://nas:18787", "", "1", true},
		{"rewritten-host", "https://tv.example:8443", "same-origin", "1", true},
		{"wrong-origin", "https://elsewhere.example", "", "1", false},
		{"cross-site", "https://elsewhere.example", "cross-site", "1", false},
		{"same-site-not-origin", "https://other.example", "same-site", "1", false},
		{"missing-header", "https://tv.example", "same-origin", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://nas:18787/api/login", strings.NewReader("{}"))
			r.Header.Set("Origin", c.origin)
			if c.fetch != "" {
				r.Header.Set("Sec-Fetch-Site", c.fetch)
			}
			if c.header != "" {
				r.Header.Set("X-LanIPTV", c.header)
			}
			r.Header.Set("X-Forwarded-Host", "elsewhere.example")
			r.Header.Set("X-Forwarded-Proto", "https")
			if validPost(r) != c.allow {
				t.Fatal("unexpected origin decision")
			}
		})
	}
}
func TestProxyProof(t *testing.T) {
	s := openService(t.TempDir())
	req := func(r *http.Request) *httptest.ResponseRecorder {
		r.RemoteAddr = "127.0.0.1:4421"
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	guard := req(httptest.NewRequest("GET", "http://internal/api/guard", nil))
	var v struct{ Proof string }
	if json.Unmarshal(guard.Body.Bytes(), &v) != nil || v.Proof == "" {
		t.Fatal("no proof")
	}
	cookie := guard.Result().Cookies()[0]
	for _, c := range []struct {
		name, proof, site string
		cookie            bool
		status            int
	}{
		{"filtered-headers", v.Proof, "", true, 401},
		{"missing-cookie", v.Proof, "", false, 403},
		{"bad-proof", v.Proof + "a", "", true, 403},
		{"cross-site", v.Proof, "cross-site", true, 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"_proof":"%s","Selected":["jade"]}`, c.proof)
			r := httptest.NewRequest("POST", "http://internal/api/selection", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "https://tv.example")
			if c.site != "" {
				r.Header.Set("Sec-Fetch-Site", c.site)
			}
			if c.cookie {
				r.AddCookie(cookie)
			}
			if w := req(r); w.Code != c.status {
				t.Fatalf("got %d, expected %d", w.Code, c.status)
			}
		})
	}
}
