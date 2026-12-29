package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDockerLinks(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1", "https://8.8.8.8", "http://192.168.1.1:0", "http://192.168.1.1:65536", "https://user@192.168.1.1", "http://192.168.1.1/path", "http://192.168.1.1?x", "ftp://192.168.1.1"} {
		if _, err := dockerBase(raw); err == nil {
			t.Fatal(raw)
		}
	}
	s := testLibrary(t)
	path := "/library/" + s.Default
	const base = "https://192.168.2.5:28443"
	if got := subscriptionBody(t, s, path+".m3u"); !strings.Contains(got, "http://127.0.0.1:18787/live/") {
		t.Fatal(got)
	}
	var err error
	s.advertisedBase, err = dockerBase(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	for ext, want := range map[string][]string{".m3u": {"/live/", "/logo/", path + ".xml"}, ".txt": {"/live/"}, ".xml": {"/logo/"}} {
		got := subscriptionBody(t, s, path+ext+"?ip=127.0.0.1")
		for _, part := range want {
			if !strings.Contains(got, base+part) {
				t.Fatal(got)
			}
		}
	}
	dockerHostIP = "192.168.2.5"
	defer func() { dockerHostIP = "" }()
	if endpoint("192.168.2.5:8080") {
		t.Fatal("NAS allowed as upstream")
	}
}

func TestDockerFirstLogin(t *testing.T) {
	s := openService(t.TempDir())
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://nas/api/"+path, strings.NewReader(body))
		r.RemoteAddr = "192.168.8.56:5566"
		r.Header.Set("X-LanIPTV", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	setup := func() bool {
		return strings.Contains(request(http.MethodGet, "state", "").Body.String(), `"setup":true`)
	}
	if setup() {
		t.Fatal("native mode offered setup")
	}
	s.setupCode = "code"
	if !setup() {
		t.Fatal("setup not offered")
	}
	for _, body := range []string{`{"Password":"test-only"}`, `{"SetupCode":"code","Password":"short"}`} {
		if request("POST", "login", body).Code != 400 {
			t.Fatal("invalid initialization accepted")
		}
	}
	if request("POST", "login", `{"SetupCode":"code","Password":"test-only"}`).Code != 200 || setup() {
		t.Fatal("initial login")
	}
	if request("POST", "login", `{"SetupCode":"code","Password":"other-password"}`).Code != 401 {
		t.Fatal("code reused")
	}
	s = openService(s.data)
	if setup() || request("POST", "login", `{"Password":"test-only"}`).Code != 200 {
		t.Fatal("restart")
	}
}
