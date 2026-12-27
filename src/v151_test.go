package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLegacyOutputAndHold(t *testing.T) {
	for raw, want := range map[string]string{
		`{"Transport":"direct","Mode":"manual"}`: "direct",
		`{"Mode":"manual"}`:                      "nas",
		`{"Transport":"nas","Mode":"multi"}`:     "nas",
		`{"Transport":"nas","Mode":"auto"}`:      "nas",
		"null":                                   "nas",
	} {
		s := testLibrary(t)
		b, _ := json.Marshal(s.DB)
		var saved map[string]any
		json.Unmarshal(b, &saved)
		saved["Libraries"].([]any)[0].(map[string]any)["Output"] = json.RawMessage(raw)
		saved["OutputMigrated"] = true
		saved["Policy"].(map[string]any)["Protection"] = json.RawMessage(`{"Hold":true,"Enhanced":true,"Manual":false,"Seconds":4,"Stall":10,"Count":2,"Window":15}`)
		saved["Pending"] = saved["Policy"]
		path := filepath.Join(s.data, "state.json")
		if e := atomic(path, saved); e != nil {
			t.Fatal(e)
		}
		next := openService(s.data)
		if !next.Policy.Protection.Hold || next.library(s.Default).Output.Transport != want {
			t.Fatal(raw)
		}
		next.save()
		b, _ = os.ReadFile(path)
		if strings.Contains(string(b), `"Enhanced"`) || strings.Contains(string(b), `"Stall"`) || strings.Contains(string(b), `"Mode":"multi"`) {
			t.Fatal("obsolete settings persisted")
		}
	}
}

func TestPassiveWaitAndSharedTS(t *testing.T) {
	s := testLibrary(t)
	v, session, ok := s.beginPlay(httptest.NewRequest("GET", "/", nil), "jade", s.Default, s.Records["jade"].Routes, 1, "", true)
	if !ok {
		t.Fatal("line unavailable")
	}
	shared := &stream{watchers: map[string]relayWatch{}, progress: time.Now()}
	s.ts.streams[v.URL] = shared
	s.watchRelay(v.URL, session)
	w := shared.watchers[session].wait
	defer w.finish()
	w.Lock()
	w.since = time.Now().Add(-gapWarning)
	w.Unlock()
	w.check()
	p := s.monitor.find(session)
	if !p.stalled() {
		t.Fatal("missing warning")
	}
	w.pause(true)
	if p.stalled() || s.ts.streams[v.URL] != shared || s.monitor.events[len(s.monitor.events)-1].Kind != "恢复" {
		t.Fatal("recovery")
	}
}

func TestFirstFailureStillPinsRoute(t *testing.T) {
	old := client
	defer func() { client = old }()
	for _, protocol := range []string{"HLS", "HTTP-TS"} {
		s := testLibrary(t)
		requests := make(chan string, 10)
		client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
			requests <- r.URL.Host
			return nil, os.ErrNotExist
		})}
		rows := s.Records["jade"].Routes
		rows[0].Protocol = protocol
		for i := 0; i < 2; i++ {
			w := httptest.NewRecorder()
			s.play(w, httptest.NewRequest("GET", "/live/jade.m3u8", nil))
			if w.Code != 503 || len(requests) != 1 || <-requests != "first.example" {
				t.Fatal(protocol, i, w.Code, len(requests))
			}
			rows[0], rows[1] = rows[1], rows[0]
		}
	}
}

func TestDirectLibraryDoesNotMonitorLegacyLinks(t *testing.T) {
	s := testLibrary(t)
	r := httptest.NewRequest("GET", "/live/"+s.Default+"/jade.m3u8", nil)
	rows := s.Records["jade"].Routes
	v, session, ok := s.beginPlay(r, "jade", s.Default, rows, 1, "", true)
	if !ok {
		t.Fatal("no selection")
	}
	s.sample(session, digest("jade"+v.URL), Metric{Size: 1024}, "")
	if !s.monitor.active(now()) {
		t.Fatal("missing protection")
	}
	l := clone(*s.library(s.Default))
	l.Output = &Output{"direct"}
	if _, _, err := s.change(Request{Op: "edit", ID: l.ID, Library: l}); err != nil {
		t.Fatal(err)
	}
	rows[0], rows[1] = rows[1], rows[0]
	got, session, ok := s.beginPlay(r, "jade", s.Default, rows, 1, "", false)
	if !ok || got.URL != v.URL || session != "" || len(s.monitor.sessions) != 0 || s.monitor.active(now()) {
		t.Fatal("stale monitoring or changed route")
	}
}
