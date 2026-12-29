package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUpgradeLibraries(t *testing.T) {
	d := t.TempDir()
	dir = d
	if e := writePassword(dir, "temporary-migration"); e != nil {
		t.Fatal(e)
	}
	cred, _ := os.ReadFile(filepath.Join(d, "credential.json"))
	old := DB{Settings: Settings{Times: []string{"07:10", "19:00"}, Selected: []string{"jade", "cctv1"}, Guide: "https://example.org/epg", Extra: []string{"https://example.org/hd"}}}
	if e := atomic(filepath.Join(d, "state.json"), old); e != nil {
		t.Fatal(e)
	}
	s := openService(d)
	id := s.Default
	if len(s.Inputs) != len(builtins())+2 || len(s.library(id).Items) != 2 {
		t.Fatal("migration")
	}
	req := Request{Op: "add", IDs: []string{"jade", "jade", "cctv2"}, Name: "卧室", Targets: []string{id}}
	msg, _, e := s.change(req)
	if e != nil || !strings.Contains(msg, "新增 3 项") {
		t.Fatal(msg, e)
	}
	l := clone(s.Libraries[1])
	l.Name = "卧室投影"
	l.Items[0].Name = "测试 & 频道"
	l.Items[0].Group = "自定义"
	if _, _, e := s.change(Request{Op: "edit", ID: l.ID, Library: l}); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.change(Request{Op: "add", Targets: []string{id, "missing"}, IDs: []string{"cctv3"}}); e == nil || has(s.library(id), "cctv3") {
		t.Fatal("partial write")
	}
	s = openService(d)
	b, _ := os.ReadFile(filepath.Join(d, "credential.json"))
	copies, _ := filepath.Glob(filepath.Join(d, "backup-*/credential.json"))
	if !bytes.Equal(b, cred) || len(copies) != 1 || s.Default != id || !slices.Equal(old.Settings.Times, s.Settings.Times) {
		t.Fatal("credential or schedule changed")
	}
	localOnly = true
	defer func() { localOnly = false }()
	s.Records["jade"] = Record{Routes: []Route{{Candidate: Candidate{URL: "https://example.org/jade"}}}}
	fetch := func(suffix string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.export(w, httptest.NewRequest("GET", "/library/"+l.ID+suffix, nil))
		return w
	}
	for _, suffix := range []string{".m3u", ".txt", ".xml"} {
		w := fetch(suffix)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "测试") {
			t.Fatal(w.Body.String())
		}
	}
	if !strings.Contains(fetch(".m3u?group=0&logo=0&epg=0").Body.String(), "tvg-logo") || fetch(".m3u?scope=good").Code != 200 {
		t.Fatal("scopes")
	}
	if _, _, e := s.change(Request{Op: "delete", ID: l.ID}); e != nil || fetch(".xml").Code != 404 || fetch(".m3u").Code != 404 {
		t.Fatal("deletion")
	}
}
func TestReclassifyAndPreview(t *testing.T) {
	s := openService(t.TempDir())
	o := Source{ID: "my", File: true, Name: "移动测试"}
	b := []byte("阳江综合,https://tv.example/1\n广东珠江,https://tv.example/2\n翡翠台,https://tv.example/3\n翡翠台,https://tv.example/3\n翡翠台,http://10.0.0.1:8888/test\n")
	p, e := s.prepare(context.Background(), o, b)
	if e != nil {
		t.Fatal(e)
	}
	st, _ := s.inspect(o, p.Rows, nil)
	if st.Duplicate != 1 || st.Accepted != 1 || s.input("my") != nil || st.Reasons["分组 · 地方台"] != 2 {
		t.Fatal(st)
	}
	s.prepared["preview"] = p
	if _, run, e := s.change(Request{Op: "commit", IDs: []string{"preview"}}); e != nil || run != "import:my" {
		t.Fatal(run, e)
	}
	pol := s.Policy
	pol.Groups = append(slices.Clone(pol.Groups), "地方台")
	pol.Local = "阳江"
	id := compile(pol).channel(p.Rows[0]).ID
	if _, _, e := s.change(Request{Op: "policy", Policy: pol, Times: []string{"07:30"}}); e != nil {
		t.Fatal(e)
	}
	s = openService(s.data)
	if len(s.Pool[id]) != 1 || s.excluded[id] != "" {
		t.Fatal(s.Pool[id], s.excluded[id])
	}
	pol.Block = "=阳江综合"
	s.Policy = pol
	s.rebuild()
	if len(s.Pool[id]) > 0 || s.excluded[id] != "频道黑名单" {
		t.Fatal("blacklist")
	}
	pol.White = pol.Block
	if validate(pol, s.Settings.Times) == nil {
		t.Fatal("conflict")
	}
	o.Trust = "10.0.0.1:8888"
	pol.Networks = []string{"局域网"}
	if compile(pol).reject(o, p.Rows[4]) != "" {
		t.Fatal("explicit LAN source")
	}
	o.File = false
	if compile(pol).reject(o, p.Rows[4]) == "" {
		t.Fatal("remote to LAN")
	}
}
func TestLibraryQuality(t *testing.T) {
	s := openService(t.TempDir())
	var rows []Route
	for i := range 8 {
		rows = append(rows, Route{Candidate: Candidate{"jade", fmt.Sprintf("https://t%d.example/a", i), "seed"}, Sample: Sample{Height: 720, Speed: 12, Codec: "H264"}, OK: 10, Total: 10})
	}
	rows[0].Height = 1080
	s.Records["jade"] = Record{Routes: s.ranked("jade", rows)}
	if len(s.routes("jade", nil)) != 5 || len(s.routes("jade", &Library{Override: true, Strict: true, Min: 1080})) != 1 {
		t.Fatal("top5 or library filter")
	}
	s.Pin["jade"] = digest("jade" + rows[2].URL)
	if s.ranked("jade", rows)[0].URL != rows[2].URL {
		t.Fatal("pin")
	}
}
func TestVideoSample(t *testing.T) {
	b, e := os.ReadFile(os.Getenv("SAMPLE_TS"))
	if e != nil {
		t.Skip("optional generated video")
	}
	var ts Sample
	inspectTS(&ts, b)
	t.Log("Native TS", ts)
	if ts.Codec != "H264" || ts.Height != 288 || ts.FPS != 25 || ts.Audio != "aac" {
		t.Fatal(ts)
	}
	old, f := client, ff
	ff = os.Getenv("FF")
	defer func() { client = old; ff = f }()
	seq := 0
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		p := b
		if strings.HasSuffix(r.URL.Path, "m3u8") {
			seq++
			p = []byte(fmt.Sprintf("#EXTM3U\n#EXT-X-MEDIA-SEQUENCE:%d\n#EXTINF:0.1,\na.ts\n", seq))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(p)), ContentLength: int64(len(p)), Request: r}, nil
	})}
	for _, u := range []string{"https://tv.example/test.m3u8", "https://tv.example/live.ts"} {
		s, e := check(context.Background(), u, "")
		t.Log(s, e)
		if e != nil || ff != "" && (s.Height != 288 || s.FPS != 25 || s.Codec != "H264" || s.Audio != "aac") {
			t.Fatal("video sample", s, e)
		}
	}
}
func TestGuideMappingAndTrends(t *testing.T) {
	s := openService(t.TempDir())
	stamp := func(n int64) string { return time.Unix(n, 0).In(tz).Format("20060102150405 -0700") }
	b := []byte(fmt.Sprintf(`<tv><channel id="x"><display-name>Unknown</display-name></channel><programme channel="x" start="%s" stop="%s"><title>测试</title></programme></tv>`, stamp(now()-100), stamp(now()+1000)))
	o := Source{ID: "guide", Name: "guide", Guide: true, Mapping: "x=翡翠台", File: true}
	p, e := s.prepare(context.Background(), o, b)
	if e != nil || len(p.Guide["jade"]) != 1 {
		t.Fatal(p, e)
	}
}
func TestCatalogSnapshots(t *testing.T) {
	if os.Getenv("FIXTURES") == "" {
		t.Skip("optional local feeds")
	}
	s := openService(t.TempDir())
	for i, k := range []string{"live.m3u", "hk", "fm", "gd", "cn", "tv", "tw", "guardian", "orgcn", "orghk", "orgmo", "orgtw"} {
		b, e := os.ReadFile("../work/data/" + k)
		if e != nil {
			t.Fatal(e)
		}
		s.raw[fmt.Sprint("f", i)] = parseRaw(b)
	}
	s.rebuild()
	w := httptest.NewRecorder()
	s.summary(w, httptest.NewRequest("GET", "/", nil))
	n := 0
	for _, ls := range s.Pool {
		n += len(ls)
	}
	t.Log("catalog", len(s.catalog), "pool", len(s.Pool), "routes", n, "jade", len(s.Pool["jade"]), "summary bytes", w.Body.Len())
	if len(s.Pool["jade"]) < 1 || len(s.Pool) < 200 {
		t.Fatal("snapshot")
	}
}

func TestActiveStopAndProgress(t *testing.T) {
	s := openService(t.TempDir())
	old := client
	defer func() { client = old }()
	started := make(chan bool, 1)
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		started <- true
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	s.Records["jade"] = Record{Routes: []Route{{Candidate: s.Pool["jade"][0], At: now()}}}
	if !s.start("one", "jade") {
		t.Fatal("did not start")
	}
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("not checking")
	}
	w := httptest.NewRecorder()
	s.progress(w, httptest.NewRequest("GET", "/?ids=jade", nil))
	if !strings.Contains(w.Body.String(), "检测中") || !strings.Contains(w.Body.String(), `"Running":true`) {
		t.Fatal(w.Body.String())
	}
	s.Lock()
	s.cancel()
	s.Unlock()
	for range 400 {
		time.Sleep(10 * time.Millisecond)
		s.RLock()
		j := s.Job
		count := len(s.Records["jade"].Routes)
		s.RUnlock()
		if !j.Running {
			if count != 1 || j.Title != "已停止" {
				t.Fatal(j, count)
			}
			return
		}
	}
	t.Fatal("cancel failed")
}
func TestNativeHLSWindow(t *testing.T) {
	old := client
	defer func() { client = old }()
	b := make([]byte, 188*100)
	for i := 0; i < len(b); i += 188 {
		b[i] = 0x47
	}
	halt := make(chan struct{})
	defer close(halt)
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		rd, wr := io.Pipe()
		go func() {
			defer wr.Close()
			for {
				select {
				case <-halt:
					return
				case <-r.Context().Done():
					return
				case <-time.After(40 * time.Millisecond):
					if _, e := wr.Write(b); e != nil {
						return
					}
				}
			}
		}()
		return &http.Response{StatusCode: 200, Body: rd, Request: r}, nil
	})}
	relay := newRelay()
	w := httptest.NewRecorder()
	if !relay.play(context.Background(), w, "https://stream.example/video") {
		t.Fatal("no TS window")
	}
	path := strings.Split(w.Body.String(), "\n")[5]
	w = httptest.NewRecorder()
	relay.serve(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 || w.Body.Len() < 188 || w.Body.Len()%188 != 0 {
		t.Fatal(w.Code, w.Body.Len())
	}
}

func TestDisableBackupPreservesPin(t *testing.T) {
	s := openService(t.TempDir())
	id := "jade"
	a, b := s.Pool[id][0], s.Pool[id][1]
	s.Records[id] = Record{Routes: []Route{{Candidate: a}, {Candidate: b}}, Checked: now()}
	toggle := func(mode string, c Candidate, enabled bool) {
		t.Helper()
		if _, _, err := s.change(Request{Op: "line", ID: id, Key: digest(id + c.URL), Mode: mode, Enabled: enabled}); err != nil {
			t.Fatal(err)
		}
	}
	toggle("pin", a, true)
	toggle("disable", b, false)
	if s.Pin[id] != digest(id+a.URL) || !s.Disabled[digest(id+b.URL)] {
		t.Fatal("disabling a backup must not remove an independent pin")
	}
	s = openService(s.data)
	if s.Pin[id] != digest(id+a.URL) {
		t.Fatal("pin lost on restart")
	}
	toggle("disable", a, false)
	if s.Pin[id] != "" {
		t.Fatal("disabled route is still pinned")
	}
}
