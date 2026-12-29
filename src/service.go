package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

type Route struct {
	Candidate
	Sample
	OK, Total int
	Score     float64
	At        int64
}
type Record struct {
	Routes            []Route
	Failures          map[string]int
	Checked, LastGood int64
	Tried             int
}
type History struct {
	OK, Total int
	At        int64
	Sig       string
	Hits      []Hit
	Error     string
}
type Settings struct {
	Times    []string
	Extra    []string
	Guide    string
	Selected []string
	LAN      string
}
type Status struct {
	Source, State string
	Count         int
	At            int64
}
type DB struct {
	Workspace
	Records            map[string]Record
	History            map[string]History
	Settings           Settings
	Sources            []Status
	LastFull, LastJade int64
	Slot               string
}
type Job struct {
	Key, Target       string
	Force, Paused     bool
	Bytes             int64
	Mode, Title       string
	Done, Total, Pass int
	SourceFailures    int
	Started, Ended    int64
	Running           bool
}
type Service struct {
	advertisedBase string
	setupCode      string // guarded by loginLock
	reverse        map[string]string
	protected      map[string]bool
	oldIDs         map[string][]string
	guideSlotBusy  bool
	monitor        Monitor
	logoSources    map[string][]string
	guideOwner     map[string]string
	guideKeys      map[string]string
	marks          markStore

	raw                    map[string][]Raw
	guides                 map[string]map[string][]Show
	catalog                map[string]Channel
	types, excluded, areas map[string]string
	owners                 map[string][]string
	order                  []string
	testing                map[string]bool
	prepared               map[string]Prepared
	ts                     *TSRelay

	sync.RWMutex
	data string
	DB
	Pool        map[string][]Candidate
	Job         Job
	Shows       map[string][]Show
	GuideStatus []Status
	cancel      context.CancelFunc
	sessions    map[string]int64
	tickets     *Tickets
}

func atomic(name string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	tmp := name + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, name)
}
func (s *Service) save() {
	if e := atomic(filepath.Join(s.data, "state.json"), s.DB); e != nil {
		fmt.Println("写入状态失败", e)
	}
}
func load(file string, v any) bool {
	data, e := os.ReadFile(file)
	return e == nil && json.Unmarshal(data, v) == nil
}
func openService(dir string) *Service {
	os.MkdirAll(dir, 0700)
	s := &Service{data: dir, sessions: map[string]int64{}, Shows: map[string][]Show{}, tickets: newTickets()}
	s.Settings = Settings{Times: []string{"06:30", "19:30"}, Selected: []string{"jade"}}
	existing := load(filepath.Join(dir, "state.json"), &s.DB)
	if _, e := os.Stat(filepath.Join(dir, "state.json")); !existing && !os.IsNotExist(e) {
		panic("配置文件无法读取，已停止写入")
	}
	if s.Records == nil {
		s.Records = map[string]Record{}
	}
	if s.History == nil {
		s.History = map[string]History{}
	}
	if s.Schema == 0 && existing {
		load(filepath.Join(dir, "pool.json"), &s.Pool)
	}
	load(filepath.Join(dir, "guide.json"), &s.Shows)
	load(filepath.Join(dir, "guide-status.json"), &s.GuideStatus)
	s.prepared = map[string]Prepared{}
	s.ts = newRelay()
	s.ts.sample = s.sample
	s.migrate(existing)
	return s
}
func score(h History, a Sample) float64 {
	stable := (float64(h.OK) + 1) / (float64(h.Total) + 2)
	throughput := math.Min(1, math.Log1p(a.Speed)/math.Log(26))
	speed := math.Min(1, a.Rate/1.6)
	if a.Rate == 0 {
		speed = .48
	}
	v := stable*55 + throughput*15 + speed*20 + 10/(1+float64(a.Latency)/800)
	if a.Rate > 0 && a.Rate < 1 {
		v *= .65
	}
	return math.Round(v*10) / 10
}
func best(rows []Route) []Route {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Score == rows[j].Score {
			return rows[i].Speed > rows[j].Speed
		}
		return rows[i].Score > rows[j].Score
	})
	return slices.Clone(rows[:min(5, len(rows))])
}
func slot(t time.Time, times []string) string {
	out := ""
	for i := 0; i < 2; i++ {
		for _, clock := range times {
			v := t.AddDate(0, 0, -i).Format("2006-01-02 ") + clock
			if v <= t.Format("2006-01-02 15:04") && v > out {
				out = v
			}
		}
	}
	return out
}
