package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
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

func testLibrary(t *testing.T) *Service {
	t.Helper()
	s := openService(t.TempDir())
	before := localOnly
	localOnly = true
	t.Cleanup(func() { localOnly = before })
	l := s.library(s.Default)
	l.Items = []Entry{{ID: "jade"}}
	l.Output = &Output{"nas"}
	routes := []Route{}
	for i, name := range []string{"first", "second", "third"} {
		routes = append(routes, Route{Candidate: Candidate{"jade", "https://" + name + ".example/index.m3u8?token=secret", "seed"}, Sample: Sample{Height: 1080 - i*180, Codec: "H264", Protocol: "HLS"}})
	}
	s.Records["jade"] = Record{Checked: now(), Routes: routes}
	return s
}
func TestFixedAndOldLinks(t *testing.T) {
	s := testLibrary(t)
	l := s.library(s.Default)
	getList := func(suffix string, want int) string {
		w := httptest.NewRecorder()
		s.export(w, httptest.NewRequest("GET", "/library/"+l.ID+suffix, nil))
		if w.Code != 200 || strings.Count(w.Body.String(), "/live/") != want || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(w.Code, w.Body)
		}
		return w.Body.String()
	}
	getList(".txt?group=0", 3)
	getList(".txt?lines=2", 3)
	b := getList(".m3u", 3)
	rank := 0
	for _, line := range strings.Split(b, "\n") {
		if strings.HasPrefix(line, "http") {
			rank++
			if !strings.HasSuffix(line, fmt.Sprintf(".m3u8?rank=%d", rank)) {
				t.Fatal(line)
			}
		}
	}
	if rank != 3 {
		t.Fatal("missing route")
	}
	l.Override, l.Strict, l.Min = true, true, 1080
	if !strings.Contains(getList(".m3u", 1), "?rank=1") {
		t.Fatal("single route")
	}
	l.Min = 2160
	getList(".m3u", 0)
	getList(".txt", 0)
	if strings.Contains(getList(".xml", 0), "<channel ") {
		t.Fatal("orphan EPG")
	}
}
func TestPlaybackSampling(t *testing.T) {
	s := testLibrary(t)

	old := client
	t.Cleanup(func() { client = old })
	bad := map[string]bool{"second.example": true}
	calls := map[string]int{}
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		host := r.URL.Host
		calls[host]++
		b := []byte("#EXTM3U\n#EXTINF:6,\nseg.ts?token=secret\n")
		if strings.HasSuffix(r.URL.Path, "ts") {
			b = bytes.Repeat(append([]byte{0x47}, make([]byte, 187)...), 30)
			if bad[host] {
				b = []byte("html error")
			}
		}
		return &http.Response{Request: r, StatusCode: 200, ContentLength: int64(len(b)), Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}
	play := func(path string, status int) string {
		w := httptest.NewRecorder()
		s.play(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(w.Code, path, w.Body)
		}
		return w.Body.String()
	}
	base := "/live/" + s.Default + "/jade.m3u8"
	ticket := func(url string) string { return strings.Split(play(url, 200), "\n")[2] }
	play(ticket(base+"?preview=1"), 200)
	if len(s.monitor.sessions) != 0 || len(s.monitor.events) != 0 {
		t.Fatal("preview tracked")
	}
	play(base+"?rank=4", 503)
	media := ticket(base)
	if s.monitor.active(now()) {
		t.Fatal("playlist only")
	}
	play(media, 200)
	var p *Playing
	for _, v := range s.monitor.sessions {
		p = v
	}
	if p == nil || !s.monitor.active(now()) || p.Metrics[0].Rate <= 0 || p.Bytes != 188*30 {
		t.Fatal(p)
	}
	s.sample(p.Session, p.selected, Metric{Rate: .2, Up: 5000, Down: 5500}, "")
	if p.slow {
		t.Fatal("downstream counted as slow upstream")
	}
	s.sample(p.Session, p.selected, Metric{Rate: .2, Up: 5000}, "")
	if !p.slow {
		t.Fatal("missing warning")
	}
	bad["first.example"] = true
	play(media, 200)
	rec := s.Records["jade"]
	rec.Routes[0], rec.Routes[1] = rec.Routes[1], rec.Routes[0]
	if ticket(base+"?rank=1") != media || calls["second.example"] != 0 || calls["third.example"] != 0 || len(s.monitor.sessions) != 1 {
		t.Fatal("unexpected line change", calls)
	}
	if s.monitor.active(now() + 46) {
		t.Fatal("session expiry")
	}
	w := httptest.NewRecorder()
	s.activity(w, httptest.NewRequest("GET", "/api/activity?session="+p.Session, nil))
	body := w.Body.String()
	if !json.Valid(w.Body.Bytes()) || strings.Contains(body, "secret") || strings.Contains(body, "Switches") || !strings.Contains(body, "低速") || !strings.Contains(body, "分片无有效媒体头") {
		t.Fatal(body)
	}
	p.Last = now() - 46
	ticket(base)
	if calls["second.example"] != 1 {
		t.Fatal("expired session did not refresh rank")
	}
}
func TestTaskSlotsAndMerge(t *testing.T) {
	s := openService(t.TempDir())
	s.Job.Running = true
	t0 := time.Date(2026, 12, 17, 8, 15, 0, 0, tz)
	q := Plan{On: true, Kind: "weekly", Days: []int{4}, Times: []string{"08:15"}}
	if q.next(t0.Unix()) != t0.AddDate(0, 0, 7).Unix() {
		t.Fatal("weekly")
	}
	if (Plan{On: true, Kind: "interval", Minutes: 45}).next(t0.Unix()) != t0.Unix()+2700 {
		t.Fatal("interval")
	}
	a := Plans{Sources: q, Guide: q, Check: q, Mine: q, FocusOn: true, Every: 30, Retry: 10}
	s.Policy.Schedule = &a
	for k := range a.list() {
		s.PlanSlots[k] = t0.Unix() - 60
	}
	s.tick(t0, false)
	s.tick(t0, false)
	if len(s.Queue) != 1 || s.Queue[0].Mode != "full" {
		t.Fatal(s.Queue)
	}
	s = openService(s.data)
	s.Job.Running = true
	s.tick(t0, false)
	if len(s.Queue) != 1 {
		t.Fatal("lost or replayed queue")
	}
	s.Queue = nil
	s.Policy.Schedule.Check.On = false
	s.tick(t0.AddDate(0, 0, 7), false)
	if len(s.Queue) != 3 || s.Queue[0].Mode != "sources" || s.Queue[1].Mode != "guide" || s.Queue[2].Mode != "mine" {
		t.Fatal(s.Queue)
	}
}
func TestHoldAndGuide(t *testing.T) {
	s := openService(t.TempDir())
	s.Policy.Protection.Hold = true
	for i := range s.Inputs {
		s.Inputs[i].Off = true
	}
	s.monitor.sessions = map[string]*Playing{"tv": {Media: now(), Last: now()}}
	s.Job = Job{Running: true, Mode: "check"}
	s.enqueue(RequestJob{Mode: "guide"})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if s.waitPlayback(ctx) || !s.Job.Paused || len(s.Queue) != 0 {
		t.Fatal("guide while paused")
	}
	s.Job.Force = true
	if !s.waitPlayback(context.Background()) || s.Job.Paused {
		t.Fatal("force once")
	}
}
func TestLogoAndGuideMetadata(t *testing.T) {
	s := openService(t.TempDir())
	if _, err := normalPNG([]byte("not an image")); err == nil {
		t.Fatal("invalid accepted")
	}
	w := httptest.NewRecorder()
	s.handleMark(w, httptest.NewRequest("POST", "/", nil), Request{Op: "save", ID: "jade", Key: "upload", Data: noMark})
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	s = openService(s.data)
	w = httptest.NewRecorder()
	s.logo(w, httptest.NewRequest("GET", "/logo/jade.png", nil))
	if _, err := png.Decode(w.Body); err != nil || s.Marks["jade"] != "upload" {
		t.Fatal(err)
	}
	rows := parseRaw([]byte("#EXTM3U\n#EXTINF:-1 tvg-logo=\"https://public.example/icon.jpg\",翡翠台\nhttps://tv.example/channel.m3u8\n"))
	if len(rows) != 1 || rows[0].Logo == "" {
		t.Fatal(rows)
	}
	s.prepared = map[string]Prepared{"test": {Rows: append(rows, rows...), Source: Source{ID: "test"}}}
	w = httptest.NewRecorder()
	s.previewStats(w, Request{IDs: []string{"test"}})
	if !strings.Contains(w.Body.String(), "\"Inside\":1") || !strings.Contains(w.Body.String(), "\"New\":1") {
		t.Fatal(w.Body)
	}
	st := func(t int64) string { return time.Unix(t, 0).In(tz).Format("20060102150405 -0700") }
	b := []byte(fmt.Sprintf("<tv><channel id=\"abc\"><display-name>翡翠台</display-name></channel><channel id=\"x\"><display-name>翡翠台</display-name></channel><programme channel=\"x\" start=\"%s\" stop=\"%s\"><title>节目</title></programme></tv>", st(now()-15), st(now()+500)))
	o := Source{ID: "epgtest", Guide: true, File: true}
	p, e := s.prepare(context.Background(), o, b)
	if e != nil || !p.Meta["jade"].Conflict {
		t.Fatal(e, p.Meta)
	}
	o.Mapping = "x=翡翠台"
	p, e = s.prepare(context.Background(), o, b)
	if e != nil || p.Meta["jade"].Basis != "手动映射" || p.Meta["jade"].Conflict {
		t.Fatal(e, p.Meta)
	}
}
func TestUpgrade120State(t *testing.T) {
	s := openService(t.TempDir())
	s.Settings.Times = []string{"05:33", "18:31"}
	s.Policy.Auto = false
	s.Policy.Focus[0].Every = 41
	b, _ := json.Marshal(s.DB)
	var m map[string]any
	json.Unmarshal(b, &m)
	for _, k := range []string{"Marks", "PlanSlots", "GuideMeta", "Queue"} {
		delete(m, k)
	}
	delete(m, "OutputMigrated")
	delete(m["Policy"].(map[string]any), "Protection")
	delete(m["Policy"].(map[string]any), "Schedule")
	b, _ = json.Marshal(m)
	if e := os.WriteFile(filepath.Join(s.data, "state.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	next := openService(s.data)
	if next.plans().Check.On || next.plans().FocusOn || !slices.Equal(next.plans().Check.Times, s.Settings.Times) || next.Policy.Focus[0].Every != 41 || next.Default != s.Default || next.Policy.Protection.Hold || next.Policy.Protection != defaults().Protection {
		t.Fatal("legacy configuration changed")
	}
}
