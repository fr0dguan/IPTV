package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNames(t *testing.T) {
	for k, w := range map[string]string{"TVB翡翠台 1080P": "jade", "翡翠台(WebVTT字幕)": "jade", "CCTV-5+": "cctv5plus", "CCTV-5": "cctv5", "CCTV4K": "more00", "無綫新聞台": "hk02", "翡翠台北美版": "", "广东珠江": "", "阳江综合": "", "香港翡翠台": "jade", "CCTV-14少儿": "cctv14", "广东卫视": "ws06", "中视新闻台": "tw06"} {
		if match(k) != w {
			t.Errorf("%s got %s, expected %s", k, match(k), w)
		}
	}
}
func TestPool(t *testing.T) {
	a := parse([]byte("#EXTM3U\n#EXTINF:-1,TVB翡翠台\nhttps://a.example/jade\n翡翠台,https://a.example/jade#http://b.example/1\n阳江综合,http://other.example/live.m3u8\n翡翠台,http://127.0.0.1/x\n"), "x")
	m := merge([][]Candidate{a, a})
	if len(m) != 1 || len(m["jade"]) != 2 {
		t.Fatal(m)
	}
	if len(seeds()) < 1500 || len(cfg.Channels) < 230 || len(logos) < 220 {
		t.Fatal("seed catalog incomplete")
	}
	for _, c := range cfg.Channels {
		if c.ID == "" || byID[c.ID].Name != c.Name || match(c.Name) != c.ID {
			t.Errorf("invalid %s %s", c.Name, match(c.Name))
		}
	}
}
func TestReject(t *testing.T) {
	for _, u := range []string{"http://169.254.169.254/", "file:///tmp/a", "https://user:pass@foo.bar/", "http://[::1]/", "http://192.168.1.2/", "http://[::ffff:127.0.0.1]/", "http://100.64.0.1/"} {
		if valid(u) {
			t.Fatal(u)
		}
	}
	for _, l := range []string{"#EXT-X-ENDLIST", "#EXT-X-KEY:METHOD=AES-128,URI=\"key\"", "#EXT-X-BYTERANGE:12", "http://10.0.0.9/x"} {
		if _, e := parseHLS([]byte("#EXTM3U\n#EXTINF:3,\nx.ts\n"+l), "https://a.example/path"); e == nil {
			t.Fatal(l)
		}
	}
}
func TestRank(t *testing.T) {
	v := Sample{Speed: 8, Rate: 1.6, Latency: 60}
	if score(History{OK: 20, Total: 21}, v) <= score(History{OK: 3, Total: 15}, v) {
		t.Fatal("stability ignored")
	}
	var rs []Route
	for i := 0; i < 30; i++ {
		rs = append(rs, Route{Score: float64(i)})
	}
	rs = best(rs)
	if len(rs) != 5 || rs[0].Score != 29 || rs[4].Score != 25 {
		t.Fatal(rs)
	}
}
func TestSlot(t *testing.T) {
	xs := []string{"06:30", "19:30"}
	d := time.Date(2026, 12, 16, 6, 29, 0, 0, tz)
	if slot(d, xs) != "2026-12-15 19:30" || slot(d.Add(time.Minute), xs) != "2026-12-16 06:30" {
		t.Fatal("time")
	}
}
func TestGuide(t *testing.T) {
	stamp := func(n int64) string { return time.Unix(n, 0).In(tz).Format("20060102150405 -0700") }
	x := fmt.Sprintf(`<tv><channel id="7"><display-name>翡翠台</display-name></channel><programme channel="7" start="%s" stop="%s"><title>节目&amp;特别版</title></programme></tv>`, stamp(now()-600), stamp(now()+600))
	m, e := readXML([]byte(x))
	if e != nil || len(m["jade"]) != 1 || m["jade"][0].Title != "节目&特别版" {
		t.Fatal(m, e)
	}
}
func TestSelection(t *testing.T) {
	dir = t.TempDir()
	s := openService(dir)
	if e := writePassword(dir, "mock-test-only"); e != nil {
		t.Fatal(e)
	}
	h := s.handler()
	var cookie *http.Cookie
	req := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://nas"+path, strings.NewReader(body))
		r.RemoteAddr = "192.168.1.32:42001"
		r.Header.Set("X-LanIPTV", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if req("GET", "/api/state", "").Code != 401 {
		t.Fatal("missing auth")
	}
	w := req("POST", "/api/login", `{"Password":"mock-test-only"}`)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	cookie = w.Result().Cookies()[0]
	if req("POST", "/api/selection", `{"Selected":["jade","jade","cctv1","bogus"]}`).Code != 200 {
		t.Fatal()
	}
	if !slices.Equal(openService(dir).Settings.Selected, []string{"cctv1", "jade"}) {
		t.Fatal("persist")
	}
	localOnly = true
	defer func() { localOnly = false }()
	for _, id := range s.Settings.Selected {
		s.Records[id] = Record{Routes: []Route{{Candidate: Candidate{URL: "https://example.org/" + id}}}}
	}
	for _, path := range []string{"/list.m3u", "/list.txt", "/guide.xml", "/logo/jade.png", "/api/state"} {
		w = req("GET", path, "")
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		if path == "/list.m3u" && (strings.Count(w.Body.String(), "#EXTINF") != 2 || !strings.Contains(w.Body.String(), "/live/"+s.Default+"/jade.m3u8?rank=1") || strings.Contains(w.Body.String(), "raw.githubusercontent")) {
			t.Fatal(w.Body.String())
		}
		if path == "/api/state" && !json.Valid(w.Body.Bytes()) {
			t.Fatal("json")
		}
	}
}

type roundFunc func(*http.Request) (*http.Response, error)

func (f roundFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestProxyDoesNotFailOver(t *testing.T) {
	s := openService(t.TempDir())
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "down.example" {
			return nil, fmt.Errorf("offline")
		}
		text := "#EXTM3U\n#EXTINF:6,\nseg.ts?auth=abc\n"
		if strings.Contains(r.URL.Path, "seg.ts") {
			text = "segment bytes"
		}
		return &http.Response{Request: r, Body: io.NopCloser(strings.NewReader(text)), Header: http.Header{}, ContentLength: int64(len(text)), StatusCode: 200}, nil
	})}
	for _, u := range []string{"https://down.example/", "https://works.example/list.m3u8"} {
		r := s.Records["jade"]
		r.Routes = append(r.Routes, Route{Candidate: Candidate{URL: u}})
		s.Records["jade"] = r
	}
	one := func(path string) string {
		w := httptest.NewRecorder()
		s.play(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	w := httptest.NewRecorder()
	s.play(w, httptest.NewRequest("GET", "/live/jade.m3u8", nil))
	if w.Code != 503 {
		t.Fatal("first request used a different line", w.Code)
	}
	b := one("/live/jade.m3u8?rank=2")
	if strings.Contains(b, "auth") || !strings.Contains(b, "/media/") {
		t.Fatal(b)
	}
	if one(strings.Split(b, "\n")[2]) != "segment bytes" {
		t.Fatal("relay")
	}
}
func TestTransport(t *testing.T) {
	b := make([]byte, 188*30)
	for i := 0; i < len(b); i += 188 {
		copy(b[i:], []byte{0x47, 0x40, 1, 0x10, 0, 0, 1, 0xe0})
	}
	if !tsMedia(b) || tsMedia(bytes.Repeat([]byte("x"), 4096)) {
		t.Fatal()
	}
	if !public(net.ParseIP("1.1.1.1")) {
		t.Fatal()
	}
}
func TestTaskStop(t *testing.T) {
	s := openService(t.TempDir())
	s.Pool = map[string][]Candidate{}
	if !s.start("selected", "") {
		t.Fatal()
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.summary(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }()
	}
	wg.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for ctx.Err() == nil {
		s.RLock()
		running := s.Job.Running
		s.RUnlock()
		if !running {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timeout")
}
