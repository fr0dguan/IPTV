package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func subscriptionBody(t *testing.T, s *Service, path string) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.export(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(path, w.Code)
	}
	return w.Body.String()
}

func TestSubscriptionModes(t *testing.T) {
	s := testLibrary(t)
	id := s.Default
	path := "/library/" + id
	save := func(o Output, valid bool) {
		t.Helper()
		l := clone(*s.library(id))
		l.Output = &o
		_, _, err := s.change(Request{Op: "edit", ID: id, Library: l})
		if (err == nil) != valid {
			t.Fatal(o, err)
		}
	}
	for _, o := range []Output{{"list"}, {""}} {
		save(o, false)
	}
	rec := s.Records["jade"]
	rec.Routes[0].URL = "https://first.example/a.m3u8?quality=hd"
	rec.Routes[1].URL = "https://second.example/b.ts"
	rec.Routes[1].Protocol = "HTTP-TS"
	s.Records["jade"] = rec
	for _, o := range []Output{{"nas"}, {"direct"}} {
		save(o, true)
		for _, p := range []string{path + ".m3u", path + ".txt", "/list.m3u", "/list.txt"} {
			b := subscriptionBody(t, s, p)
			if b != subscriptionBody(t, s, p+"?mode=manual&transport=direct&lines=2&scope=good&ip=example&logo=0&group=0") {
				t.Fatal("query changed output", p)
			}
			if strings.Contains(b, "secret") {
				t.Fatal("credential leak", p)
			}
			if o.Transport == "direct" {
				if strings.HasSuffix(p, ".m3u") {
					if strings.Count(b, `tvg-name="翡翠台"`) != 2 || strings.Count(b, ",翡翠台\n") != 2 {
						t.Fatal(p, b)
					}
				} else if !strings.Contains(b, "翡翠台,"+rec.Routes[0].URL+"#"+rec.Routes[1].URL+"\n") {
					t.Fatal(p, b)
				}
				if strings.Contains(b, "/live/") || !strings.Contains(b, rec.Routes[0].URL) || !strings.Contains(b, rec.Routes[1].URL) || strings.Contains(b, " · 线路 ") {
					t.Fatal(p, b)
				}
			} else {
				want := 3
				if strings.Contains(b, ".example") || strings.Count(b, "/live/") != want {
					t.Fatal(p, b)
				}
			}
		}
		if b := subscriptionBody(t, s, path+".xml"); strings.Contains(b, ".example") || strings.Count(b, "<channel id=") != 1 {
			t.Fatal("EPG", b)
		}
	}
	if len(s.monitor.sessions) != 0 {
		t.Fatal("playlist download shouldn't create a playback session")
	}
	s = openService(s.data)
	if s.Default != id || *s.library(id).Output != (Output{"direct"}) {
		t.Fatal("direct settings lost")
	}
}

func TestSubscriptionFollowsEdits(t *testing.T) {
	s := testLibrary(t)
	id := s.Default
	path := "/library/" + id + ".m3u"
	l := clone(*s.library(id))
	s.Records["cctv1"] = s.Records["jade"]
	l.Name = "改名"
	l.Items = []Entry{{ID: "cctv1", Name: "置顶", Group: "常看"}, {ID: "jade", Name: "自定义", Group: "香港"}}
	if _, _, err := s.change(Request{Op: "edit", ID: id, Library: l}); err != nil {
		t.Fatal(err)
	}
	b := subscriptionBody(t, s, path+"?order=name")
	if !strings.Contains(b, `group-title="常看"`) || !strings.Contains(b, "自定义") || strings.Index(b, "置顶") > strings.Index(b, "自定义") {
		t.Fatal(b)
	}
	if _, _, err := s.change(Request{Op: "clone", ID: id, Name: "新副本"}); err != nil || s.Libraries[1].ID == id {
		t.Fatal(err)
	}
	l = clone(*s.library(id))
	l.Items = nil
	if _, _, err := s.change(Request{Op: "edit", ID: id, Library: l}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(subscriptionBody(t, s, path), "#EXTINF") {
		t.Fatal("stale entries")
	}
	if !strings.Contains(subscriptionBody(t, s, "/library/"+s.Libraries[1].ID+".m3u"), "自定义") {
		t.Fatal("copy lost")
	}
}

func TestUnsafeDirectRoutes(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/live", "http://192.168.1.2/live", "https://a:b@example.org/live", "https://example.org/live/name/pass/42.ts", "https://example.org/live?%74oken=sensitive", "https://example.org/a?api_key=test", "https://example.org/a?Authorization=a", "https://example.org/a|Header=foo", "file:///foo"} {
		if directRoute(Route{Candidate: Candidate{URL: raw}, Sample: Sample{Protocol: "HLS"}}) {
			t.Fatal(raw)
		}
	}
}

func TestSubscriptionDefaults(t *testing.T) {
	s := openService(t.TempDir())
	if *s.library(s.Default).Output != (Output{"nas"}) || s.Policy.Protection.Hold {
		t.Fatal("new library defaults")
	}
}

func TestTemporaryTransportAndRouteLimit(t *testing.T) {
	s := testLibrary(t)
	l := Library{Include: true, Items: []Entry{{ID: "jade"}, {ID: "cctv1"}}}
	output := func(query, format string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		s.output(w, httptest.NewRequest("POST", "/api/download?"+query, nil), l, format)
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if b := output("transport=nas&lines=0", "m3u", 200); strings.Count(b, "?rank=") != 3 || strings.Contains(b, "secret") || strings.Contains(b, "cctv1") {
		t.Fatal(b)
	}
	if b := output("transport=nas&lines=1&separate=1", "txt", 200); strings.Count(b, "?rank=") != 1 || !strings.Contains(b, "线路 1,") {
		t.Fatal(b)
	}
	output("transport=direct", "txt", 409)
	rows := s.Records["jade"].Routes
	rows[1].URL = "https://two.example/live.m3u8"
	rows[2].URL = "https://three.example/live.ts"
	rows[2].Protocol = "HTTP-TS"
	if b := output("transport=direct&lines=1", "m3u", 200); !strings.Contains(b, rows[1].URL) || strings.Contains(b, rows[2].URL) || strings.Contains(b, "secret") || !strings.Contains(b, "transport=direct") {
		t.Fatal(b)
	}
	if b := output("transport=direct", "txt", 200); !strings.Contains(b, rows[1].URL+"#"+rows[2].URL) || strings.Contains(b, "secret") {
		t.Fatal(b)
	}
	if len(s.monitor.sessions) > 0 || s.library(s.Default).Output.Transport != "nas" {
		t.Fatal("temporary export changed library or started session")
	}
}
