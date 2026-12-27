package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func id150(name string) string { return "d" + digest(normal(name)) }
func raw150(n string, i int) Raw {
	return Raw{Name: n, Group: "澳门", URL: fmt.Sprintf("https://test.example/%d.m3u8", i)}
}
func Test150Upgrade(t *testing.T) {
	s := testLibrary(t)
	d := s.data
	s.Schema = 1
	s.Book = nil
	o := Source{ID: "custom", Name: "输入", File: true}
	g := Source{ID: "epg", Name: "节目", File: true, Guide: true}
	s.Inputs = []Source{o, g}
	a, b := id150("澳门信息"), id150("澳门Macau")
	r := []Raw{raw150("澳门信息", 1), raw150("澳门信息", 2), raw150("澳门Macau", 3)}
	for _, x := range r {
		c := compile(s.Policy).channel(x)
		s.Known[c.ID] = c
	}
	s.Libraries[0].Output = &Output{"nas"}
	s.Libraries[0].Items = []Entry{{a, "自定", "分组", "03"}, {b, "", "", "04"}}
	s.Policy.Focus = []Watch{{ID: a, Every: 15, Keep: 5}}
	s.Records[a] = Record{Checked: now(), Routes: []Route{{Candidate: Candidate{a, r[0].URL, o.ID}, Sample: Sample{Protocol: "HLS"}}}}
	s.Pin[a] = digest(a + r[0].URL)
	s.History[s.Pin[a]] = History{OK: 2, At: now()}
	s.Disabled[digest(a+r[1].URL)] = true
	s.Marks[a] = "upload"
	if e := s.putMark("user:"+a, []byte("test-image")); e != nil {
		t.Fatal(e)
	}
	if e := atomic(s.cache(o), r); e != nil {
		t.Fatal(e)
	}
	if e := atomic(s.cache(g), map[string][]Show{a: {{now() - 2, now() + 600, "电视节目"}}}); e != nil {
		t.Fatal(e)
	}
	if e := s.persist(); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(filepath.Join(d, "state.json"))
	s = openService(d)
	backups, _ := filepath.Glob(filepath.Join(d, "backup-1.5-*", "state.json"))
	if len(backups) != 1 {
		t.Fatal("missing backup")
	}
	saved, _ := os.ReadFile(backups[0])
	if string(saved) != string(before) {
		t.Fatal("changed backup")
	}
	k := s.publicID(b)
	if s.Schema != 2 || s.resolveID(a) != "mo05" || s.resolveID(k) != b || !codePattern.MatchString(k) || s.catalog[a].ID != "" {
		t.Fatal(s.Book)
	}
	if s.Libraries[0].Items[0] != (Entry{"mo05", "自定", "分组", "03"}) || s.Policy.Focus[0].ID != "mo05" || s.Settings.Selected[0] != "mo05" {
		t.Fatal("references")
	}
	if s.Pin["mo05"] != digest("mo05"+r[0].URL) || s.History[s.Pin["mo05"]].OK != 2 || !s.Disabled[digest("mo05"+r[1].URL)] || len(s.Records["mo05"].Routes) != 1 {
		t.Fatal("lost routes")
	}
	s.Records[b] = Record{Routes: []Route{{Candidate: Candidate{b, r[2].URL, o.ID}, Sample: Sample{Protocol: "HLS"}}}}
	path := "/library/" + s.Default
	for _, p := range []string{path + ".m3u", "/list.m3u", "/list.txt", path + ".txt"} {
		body := subscriptionBody(t, s, p)
		if !strings.Contains(body, k+".m3u8") || !strings.Contains(body, "mo05.m3u8") || strings.Contains(body, b) || strings.Contains(body, a) {
			t.Fatal(body)
		}
	}
	for _, p := range []string{path + ".xml", "/guide.xml"} {
		body := subscriptionBody(t, s, p)
		for _, id := range []string{k, b, a, "mo05"} {
			if !strings.Contains(body, id) {
				t.Fatal(body)
			}
		}
		short := subscriptionBody(t, s, p+"?ids=short")
		if strings.Contains(short, b) || strings.Contains(short, a) || strings.Count(short, "<channel id=") != 2 || !strings.Contains(short, "电视节目") {
			t.Fatal(short)
		}
	}
	for _, id := range []string{a, "mo05", s.publicID(a)} {
		w := httptest.NewRecorder()
		s.logo(w, httptest.NewRequest("GET", "/logo/"+id+".png", nil))
		if w.Body.String() != "test-image" {
			t.Fatal("logo", id)
		}
	}
	for _, id := range []string{a, "mo05", s.publicID(a), b, k, "jade"} {
		w := httptest.NewRecorder()
		s.play(w, httptest.NewRequest("GET", "/live/"+s.Default+"/"+id+".m3u8?rank=10", nil))
		if id == "jade" && w.Code != 404 || id != "jade" && w.Code != 503 {
			t.Fatal("membership", id, w.Code)
		}
	}
	s = openService(d)
	if s.publicID(b) != k || s.resolveID(a) != "mo05" {
		t.Fatal("restart")
	}
	if _, _, e := s.change(Request{Op: "identity", Mode: "undo", ID: a}); e != nil {
		t.Fatal(e)
	}
	s = openService(d)
	if !has(&s.Libraries[0], a) || s.resolveID(a) != a || s.Policy.Focus[0].ID != a || len(s.Pool[a]) != 2 || s.Marks["mo05"] != "" {
		t.Fatal("undo")
	}
	backups, _ = filepath.Glob(filepath.Join(d, "backup-1.5-*"))
	if len(backups) != 1 {
		t.Fatal("repeat backup")
	}
}
func Test150RulesAndBatch(t *testing.T) {
	s := openService(t.TempDir())
	s.Inputs = []Source{{ID: "1", File: true}, {ID: "2", File: true}}
	for i, n := range []string{"澳门有线 CH1", "澳门Macau", "澳门有线互动新闻", "澳门卫星", "澳门葡语", "澳视葡语", "澳门测试", "澳门测试频道", "CCTV-World Geography SD (1080p)", "CGTN French (North America)"} {
		s.raw["1"] = append(s.raw["1"], raw150(n, i))
	}
	s.raw["2"] = []Raw{raw150("澳门Macau", 20)}
	s.rebuild()
	a, b := id150("澳门测试"), id150("澳门测试频道")
	if len(s.Pool["mo03"]) != 1 || len(s.Pool["mo02"]) != 2 || len(s.Pool["more06"]) != 1 || len(s.Pool["more21"]) != 0 {
		t.Fatal("rules", s.Book.Links)
	}
	for _, n := range []string{"澳门有线 CH1", "澳门Macau", "澳门有线互动新闻", "澳门测试", "澳门测试频道"} {
		if s.catalog[id150(n)].Name != n {
			t.Fatal("unsafe merge", n)
		}
	}
	if !slices.ContainsFunc(s.duplicates(), func(x Duplicate) bool { return pair(x.ID, x.Target) == pair(a, b) }) {
		t.Fatal("suggestions")
	}
	change := func(x Request) {
		t.Helper()
		x.Op = "identity"
		if _, _, e := s.change(x); e != nil {
			t.Fatal(e)
		}
	}
	m := id150("澳门Macau")
	change(Request{Mode: "scope", ID: m, Key: "mo03", Token: "1"})
	if len(s.Pool[m]) != 1 || len(s.Pool["mo03"]) != 2 {
		t.Fatal("scope")
	}
	change(Request{Mode: "unmap", ID: m, Token: "1"})
	if len(s.Pool[m]) != 2 {
		t.Fatal("unmap")
	}
	prev := clone(s.Book)
	if _, _, e := s.change(Request{Op: "identity", Mode: "merge", IDs: []string{a, b}, Targets: []string{b, a}}); e == nil || !reflect.DeepEqual(s.Book, prev) {
		t.Fatal("transaction")
	}
	change(Request{Mode: "merge", IDs: []string{a}, Targets: []string{b}})
	if len(s.Pool[b]) != 2 || s.resolveID(s.publicID(a)) != b {
		t.Fatal("merge")
	}
	change(Request{Mode: "undo", ID: a})
	if len(s.Pool[b]) != 1 || len(s.Pool[a]) != 1 || !s.Book.Separate[pair(a, b)] {
		t.Fatal("split")
	}
	s.raw["1"] = append(s.raw["1"], raw150("澳门卫星（海外版）", 100))
	s.rebuild()
	if len(s.Pool["mo03"]) != 1 || s.Book.Codes[id150("澳门卫星")] == "" {
		t.Fatal("edition")
	}
	codes := clone(s.Book.Codes)
	s.raw["1"] = nil
	s.rebuild()
	s.raw["1"] = []Raw{raw150("澳门有线 CH1", 23), raw150("澳门新台", 24)}
	s.rebuild()
	for id, k := range codes {
		if s.publicID(id) != k {
			t.Fatal("renumbered")
		}
	}
	if s.Book.Next != len(codes)+1 {
		t.Fatal("reused number")
	}
}
func Test150Snapshot(t *testing.T) {
	if os.Getenv("LANIPTV_SNAPSHOT") != "1" {
		t.Skip("local offline feed fixture")
	}
	s := openService(t.TempDir())
	count := 0
	for i, file := range strings.Fields("live.m3u hk fm gd cn tv tw guardian orgcn orghk orgmo orgtw") {
		b, e := os.ReadFile("../work/data/" + file)
		if e != nil {
			t.Fatal(e)
		}
		rows := parseRaw(b)
		s.raw[fmt.Sprint("f", i)] = rows
		count += len(rows)
	}
	s.rebuild()
	t.Log(count, len(s.Book.Codes), len(s.Book.Links), len(s.duplicates()))
	for id := range s.catalog {
		if byID[id].ID == "" && (!codePattern.MatchString(s.publicID(id)) || s.resolveID(s.publicID(id)) != id) {
			t.Fatal(id)
		}
	}
	for id, j := range s.Book.Links {
		if !rules150[folded(j.From.Name)].Auto {
			t.Fatal("ambiguous", id)
		}
	}
	if s.resolveID(id150("澳门信息")) != "mo05" || s.resolveID(id150("澳门Macau")) == "mo03" {
		t.Fatal("macau")
	}
}
