package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func prefsRequest(b Preferences) Request {
	return Request{Op: "policy", Policy: clone(b.Policy), Times: slices.Clone(b.Times), LAN: b.LAN, Base: &b}
}

func TestLiveScheduleAndPending(t *testing.T) {
	s := openService(t.TempDir())
	s.Job.Running = true
	s.GuideSlot = "independent"
	initial := s.editable()
	x := prefsRequest(initial)
	x.Times = []string{"09:05"}
	x.Policy.Startup = false
	if _, _, err := s.change(x); err != nil {
		t.Fatal(err)
	}
	if s.GuideSlot != "independent" || s.Slot == "" || s.Policy.Startup || s.Pending != nil {
		t.Fatal("schedule changed unrelated settings")
	}
	slotBefore := s.Slot
	s.Job.Running = true
	if _, _, err := s.change(Request{Op: "focus", ID: "cctv1", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	// The second window has a stale focus list. Only merge its own edits.
	x = prefsRequest(initial)
	x.Policy.Auto = false
	x.Policy.GuideTime = "04:27"
	x.Policy.Workers = 2
	x.Policy.Block = "=翡翠台"
	if _, _, err := s.change(x); err != nil {
		t.Fatal(err)
	}
	if s.GuideSlot == "independent" || s.Slot != slotBefore || s.Policy.Auto || s.Policy.GuideTime != "04:27" || s.Settings.Times[0] != "09:05" || s.Policy.Workers != 6 || s.excluded["jade"] != "" || s.Pending.Workers != 2 || len(s.Pending.Focus) != 2 {
		t.Fatal("partial merge or active task changed")
	}
	conflict := prefsRequest(initial)
	conflict.Policy.GuideTime = "06:29"
	if _, _, err := s.change(conflict); err == nil {
		t.Fatal("two editors changed same field")
	}
	conflict.Enabled = true
	if _, _, err := s.change(conflict); err == nil {
		t.Fatal("concurrent full accepted")
	}
	restart := openService(s.data)
	if restart.Pending != nil || restart.Policy.Workers != 2 || restart.excluded["jade"] != "频道黑名单" || len(restart.Policy.Focus) != 2 {
		t.Fatal("queued changes lost on restart")
	}
}

func TestPendingDiscard(t *testing.T) {
	s := openService(t.TempDir())
	s.Job.Running = true
	x := prefsRequest(s.editable())
	x.Times = []string{"12:45"}
	x.Policy.Keep = 3
	if _, _, err := s.change(x); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.change(Request{Op: "discard", Base: x.Base}); err == nil {
		t.Fatal("lost update")
	}
	b := s.editable()
	if _, _, err := s.change(Request{Op: "discard", Base: &b}); err != nil {
		t.Fatal(err)
	}
	if s.Pending != nil || s.Settings.Times[0] != "12:45" || s.Policy.Keep != 5 {
		t.Fatal("discard affected schedule")
	}
	if openService(s.data).Policy.Keep != 5 {
		t.Fatal("discard lost")
	}
}

func TestApplyAtJobBoundary(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%v", cancel), func(t *testing.T) {
			s := openService(t.TempDir())
			s.Policy.Limit = 1
			s.Policy.Retries = 0
			old := client
			entered, release := make(chan struct{}, 1), make(chan struct{})
			defer func() { client = old }()
			client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
				select {
				case entered <- struct{}{}:
				default:
				}
				select {
				case <-r.Context().Done():
				case <-release:
				}
				return nil, fmt.Errorf("mock offline")
			})}
			if !s.start("one", "jade") {
				t.Fatal("start")
			}
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("timeout")
			}
			s.Lock()
			x := prefsRequest(s.editable())
			x.Policy.Workers = 3
			x.Policy.Retries = 2
			x.Policy.Block = "=翡翠台"
			x.Times = []string{"12:15"}
			_, _, err := s.change(x)
			ok := s.Policy.Retries == 0 && s.Policy.Workers == 6 && s.Job.Running && s.excluded["jade"] == "" && s.Settings.Times[0] == "12:15"
			if cancel {
				s.cancel()
			}
			close(release)
			s.Unlock()
			if err != nil || !ok {
				t.Fatal(err, "job parameters changed")
			}
			for i := 0; i < 400; i++ {
				time.Sleep(10 * time.Millisecond)
				s.RLock()
				done := !s.Job.Running
				s.RUnlock()
				if done {
					if s.Pending != nil || s.Policy.Workers != 3 || s.Policy.Retries != 2 || s.excluded["jade"] == "" || (s.Job.Title == "已停止") != cancel {
						t.Fatal("not applied at end", s.Job)
					}
					return
				}
			}
			t.Fatal("job did not finish")
		})
	}
}

func TestClassifyAndRestore(t *testing.T) {
	s := openService(t.TempDir())
	o := s.input("f0")
	o.Name = "renamed"
	o.Off = true
	if _, run, err := s.change(Request{Op: "restore", IDs: []string{"f0"}}); err != nil || run != "" || !o.Off || o.Name == "renamed" {
		t.Fatal("reset toggled source", err)
	}
	ch := Raw{Name: "阳江综合", Group: "广东", URL: "https://tv.example/1"}
	_, a := s.inspect(*o, []Raw{ch}, nil)
	if a[0].Basis != "地区关键词" || a[0].OriginalGroup != "广东" || a[0].Type != "综合" || a[0].Group != "地方台" {
		t.Fatal(a)
	}
	s.prepared["key"] = Prepared{Source: Source{Name: "test", ID: "custom", File: true}, Rows: []Raw{ch}, At: now()}
	b := s.editable()
	if _, _, err := s.change(Request{Op: "commit", Base: &b, Policy: Policy{Overrides: "阳江综合=香港/新闻"}, IDs: []string{"key"}}); err != nil {
		t.Fatal(err)
	}
	_, a = s.inspect(*s.input("custom"), []Raw{ch}, nil)
	if a[0].Group != "香港" || a[0].Basis != "手动修正" || a[0].Type != "新闻" || a[0].Reason != "" {
		t.Fatal(a)
	}
}

func TestLibraryRankedExports(t *testing.T) {
	s := openService(t.TempDir())
	old, local := client, localOnly
	defer func() { client = old; localOnly = local }()
	localOnly = true
	l := s.library(s.Default)
	l.Items = []Entry{{ID: "jade"}}
	var rows []Route
	for i, h := range []int{1080, 720, 720, 720, 720} {
		rows = append(rows, Route{Candidate: Candidate{"jade", fmt.Sprintf("https://t%d.example/a", i), "seed"}, Sample: Sample{Height: h, Speed: 12, Codec: "H264"}, OK: 10, Total: 10})
	}
	s.Records["jade"] = Record{Routes: rows, Checked: now()}
	fetch := func(ext string) string {
		w := httptest.NewRecorder()
		s.export(w, httptest.NewRequest("GET", "/library/"+l.ID+ext, nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), ".example") {
			t.Fatal("invalid or leaked upstream", w.Code)
		}
		return w.Body.String()
	}
	for _, ext := range []string{".m3u", ".txt"} {
		l.Output = &Output{"nas"}
		b := fetch(ext + "?lines=3")
		if strings.Count(b, "/live/") != 5 || !strings.Contains(b, "?rank=5") || strings.Contains(b, " · 线路 ") {
			t.Fatal(b)
		}
		if fetch(ext+"?lines=2&separate=1") != b {
			t.Fatal("legacy options changed fixed subscription")
		}
		if ext == ".m3u" {
			var first string
			for _, row := range strings.Split(b, "\n") {
				if !strings.HasPrefix(row, "#EXTINF:") {
					continue
				}
				if first == "" {
					first = row
				}
				if row != first {
					t.Fatal("metadata differs across lines", first, row)
				}
			}
			if strings.Count(b, `tvg-name="翡翠台"`) != 5 || strings.Count(b, ",翡翠台\n") != 5 {
				t.Fatal(b)
			}
		} else if strings.Count(b, "翡翠台,") != 1 || strings.Count(b, "#http") != 4 {
			t.Fatal(b)
		}
	}
	if strings.Count(fetch(".xml?lines=3"), "<channel id=") != 1 {
		t.Fatal("duplicated EPG")
	}
	host := ""
	client = &http.Client{Transport: roundFunc(func(r *http.Request) (*http.Response, error) {
		host = r.URL.Host
		text := "#EXTM3U\n#EXTINF:6,\nseg.ts\n"
		return &http.Response{Request: r, Body: io.NopCloser(strings.NewReader(text)), Header: http.Header{}, ContentLength: int64(len(text)), StatusCode: 200}, nil
	})}
	play := func(rank string) int {
		w := httptest.NewRecorder()
		s.play(w, httptest.NewRequest("GET", "/live/"+l.ID+"/jade.m3u8?rank="+rank, nil))
		return w.Code
	}
	if play("2") != 200 || host != "t1.example" || play("3") != 200 || host != "t2.example" {
		t.Fatal("rank didn't switch", host)
	}
	rows[1], rows[2] = rows[2], rows[1]
	if play("2") != 200 || host != "t1.example" {
		t.Fatal("manual playback switched after reranking", host)
	}
	l.Override, l.Strict, l.Min = true, true, 1080
	if play("2") != 503 || strings.Count(fetch(".m3u?lines=5"), "/live/") != 1 {
		t.Fatal("ignored library requirements")
	}
	w := httptest.NewRecorder()
	s.manage(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"ID":"jade","Key":%q}`, l.ID))), "detail")
	var d struct {
		Channel  ChannelView
		Retained int
	}
	if json.Unmarshal(w.Body.Bytes(), &d) != nil || len(d.Channel.Routes) != 1 || d.Retained != 5 {
		t.Fatal("library details disagree")
	}
}

func TestProgressLargePage(t *testing.T) {
	s := openService(t.TempDir())
	w := httptest.NewRecorder()
	s.progress(w, httptest.NewRequest("GET", "/?ids="+strings.Join(s.order[:106], ","), nil))
	var v struct{ Channels []ChannelView }
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Channels) != 101 || v.Channels[100].ID != s.order[100] {
		t.Fatal("missing page or drawer")
	}
}
