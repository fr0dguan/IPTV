package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLogRetention(t *testing.T) {
	dir := t.TempDir()
	s := openService(dir)
	ts := now()
	s.Policy.Days = 45
	s.Logs = []Log{{At: ts - 46*86400}, {At: ts - 35*86400}}
	s.save()
	s = openService(dir)
	var db DB
	if !load(dir+"/state.json", &db) || len(db.Logs) != 1 || db.Logs[0].At != ts-35*86400 {
		t.Fatal(db.Logs)
	}
	p := s.Policy
	p.Days = 5
	// Isolate retention ticks from the background focus check and its log writes.
	p.Auto, p.GuideAuto = false, false
	s.activate(p)
	s.Logs = append(s.Logs, Log{At: ts - 4*86400})
	s.log(Log{Kind: "任务"})
	if len(s.Logs) != 2 {
		t.Fatal(s.Logs)
	}
	s.Logs = append(s.Logs, Log{At: ts - 5*86400})
	s.monitor.events = []Event{{At: ts - 5*86400}, {At: ts}}
	s.tick(time.Unix(ts, 0).In(tz), false)
	if len(s.Logs) != 3 || len(s.monitor.events) != 2 {
		t.Fatal("early expiration")
	}
	s.tick(time.Unix(ts+1, 0).In(tz), false)
	if len(s.Logs) != 2 || len(s.monitor.events) != 1 || !load(dir+"/state.json", &db) || len(db.Logs) != 2 {
		t.Fatal("expired logs retained")
	}
}

func TestLogPageHistory(t *testing.T) {
	s := openService(t.TempDir())
	for range 801 {
		s.Logs = append(s.Logs, Log{At: now()})
		s.monitor.events = append(s.monitor.events, Event{At: now()})
	}
	for query, want := range map[string]int{"": 750, "?logs=1": 801} {
		w := httptest.NewRecorder()
		s.activity(w, httptest.NewRequest("GET", "/api/activity"+query, nil))
		var res struct {
			Logs   []Log
			Events []Event
		}
		if json.Unmarshal(w.Body.Bytes(), &res) != nil || len(res.Logs) != want || len(res.Events) != want {
			t.Fatal(query, len(res.Logs), len(res.Events))
		}
	}
}
