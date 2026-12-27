package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestRecentTaskSummaries(t *testing.T) {
	s := openService(t.TempDir())
	s.Logs = make([]Log, 800)
	for i := range 8 {
		s.Logs = append(s.Logs, Log{Kind: "任务", Done: i + 1})
	}
	get := func(url string) []Log {
		w := httptest.NewRecorder()
		s.activity(w, httptest.NewRequest("GET", url, nil))
		var res struct{ Recent []Log }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res.Recent
	}
	for _, url := range []string{"/api/activity", "/api/activity?tasks=1"} {
		if a := get(url); len(a) != 6 || a[0].Done != 1 || a[5].Done != 6 {
			t.Fatal(a)
		}
	}
	for _, q := range []string{"session=x", "channel=jade", "task=x"} {
		if a := get("/api/activity?" + q); len(a) > 0 {
			t.Fatal("unrelated tasks", a)
		}
	}
}

func TestPreviewMatchesIntervalAnchor(t *testing.T) {
	s := openService(t.TempDir())
	s.Policy.Schedule = &Plans{Sources: Plan{Kind: "interval", On: true, Minutes: 30}, Every: 30, Retry: 10}
	ts := now()
	s.PlanSlots["sources"] = ts - 65*60
	a := s.upcoming(ts)
	if len(a) < 2 || a[0].At != ts || a[1].At != ts+25*60 {
		t.Fatal(a)
	}
	s.Policy.Schedule.Sources = Plan{Kind: "daily", On: true, Times: []string{"08:15", "08:15"}}
	if validatePlans(s.Policy) == nil {
		t.Fatal("duplicate time accepted")
	}
}
