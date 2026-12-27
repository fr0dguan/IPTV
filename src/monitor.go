package main

import (
	"fmt"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Events never contain original URLs, request headers or ticket strings.
type Event struct {
	At                                                     int64
	Origin                                                 string
	Kind, Session, Device, Channel, Library, Line, Message string
	Code                                                   int
	MS                                                     int64
}
type Metric struct {
	At, Size, Up, Down int64
	Rate, Duration     float64
	OK                 bool
	Line               string
}
type Playing struct {
	Signal                                                                   string
	waiting                                                                  map[*upstreamWait]bool
	slow                                                                     bool
	Origin                                                                   string
	Session, Device, Channel, Name, Library, Line, Source, Protocol, Quality string
	Start, Last, Media, Bytes                                                int64
	Metrics                                                                  []Metric
	selected                                                                 string
}

// Old NAS links can still be in a player's cache after a library switches
// to direct delivery. Keep their rank stable without monitoring playback.
type routeBinding struct {
	selected string
	last     int64
}

type Monitor struct {
	legacy map[string]routeBinding
	sync.Mutex
	sessions map[string]*Playing
	events   []Event
}

func (m *Monitor) active(t int64) bool {
	m.Lock()
	defer m.Unlock()
	for _, p := range m.sessions {
		if p.Media > 0 && t-p.Media < 45 {
			return true
		}
	}
	return false
}
func (m *Monitor) add(e Event) {
	if e.At == 0 {
		e.At = now()
	}
	if len(m.events) >= 3000 {
		m.events = slices.Clone(m.events[500:])
	}
	m.events = append(m.events, e)
}
func (m *Monitor) event(p *Playing, k, msg string, code int, ms int64) {
	m.add(Event{now(), p.Origin, k, p.Session, p.Device, p.Channel, p.Library, p.Line, msg, code, ms})
}
func (m *Monitor) record(e Event) { m.Lock(); defer m.Unlock(); m.add(e) }
func (s *Service) device(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return "设备 " + digest(s.tickets.Salt + ip + "|" + r.UserAgent())[:6]
}

func (m *Monitor) remember(key, selected string, t int64) {
	if m.legacy == nil {
		m.legacy = make(map[string]routeBinding)
	}
	if len(m.legacy) >= 96 {
		var oldest string
		for k, b := range m.legacy {
			if oldest == "" || b.last < m.legacy[oldest].last {
				oldest = k
			}
		}
		delete(m.legacy, oldest)
	}
	m.legacy[key] = routeBinding{selected, t}
}
func (m *Monitor) stopLibrary(id string) {
	m.Lock()
	defer m.Unlock()
	for k, p := range m.sessions {
		if p.Library == id {
			m.remember(k, p.selected, p.Last)
			delete(m.sessions, k)
		}
	}
}

// Bind the requested rank before the first upstream request. A failed load
// or concurrent refresh must never select another URL in the same session.
// Caller holds the service read lock so route metadata is consistent.
func (s *Service) beginPlay(r *http.Request, id, lib string, rows []Route, rank int, route string, track bool) (Route, string, bool) {
	m := &s.monitor
	m.Lock()
	defer m.Unlock()
	if m.sessions == nil {
		m.sessions = map[string]*Playing{}
	}
	device := s.device(r)
	key := digest(fmt.Sprintf("%s|%s|%s|%d|%s", device, id, lib, rank, route))
	t := now()
	for k, v := range m.sessions {
		if t-v.Last >= 45 {
			m.event(v, "会话", "超过 45 秒未收到请求，会话结束", 0, 0)
			delete(m.sessions, k)
		}
	}
	preview := r.URL.Query().Get("preview") == "1"
	p := m.sessions[key]
	if !preview {
		if b, ok := m.legacy[key]; ok && t-b.last < 45 {
			route = b.selected
		}
	}
	if track && p != nil {
		p.Last = t
		route = p.selected
	}
	if route != "" {
		rank = 1 + slices.IndexFunc(rows, func(v Route) bool { return digest(id+v.URL) == route })
	}
	if rank < 1 || rank > len(rows) {
		if track && p != nil {
			m.event(p, "清单", "所选线路已不可用", 503, 0)
		}
		return Route{}, "", false
	}
	v := rows[rank-1]
	if !track {
		if !preview {
			m.remember(key, digest(id+v.URL), t)
		}
		return v, "", true
	}
	delete(m.legacy, key)
	if p != nil {
		return v, p.Session, true
	}
	if len(m.sessions) >= 96 {
		var oldest string
		for k, v := range m.sessions {
			if oldest == "" || v.Last < m.sessions[oldest].Last {
				oldest = k
			}
		}
		delete(m.sessions, oldest)
	}
	source := v.Source
	if o := s.input(v.Source); o != nil {
		source = o.Name
	}
	selected := digest(id + v.URL)
	p = &Playing{Session: random()[:16], Device: device, Channel: id, Name: s.info(id).Name, Library: lib, Start: t, Last: t,
		selected: selected, Line: selected[:8], Source: source, Origin: v.Source, Protocol: v.Protocol, Quality: v.Codec}
	if p.Protocol == "" {
		p.Protocol = "HLS"
	}
	if v.Height > 0 {
		p.Quality = fmt.Sprintf("%dp %s", v.Height, v.Codec)
	}
	m.sessions[key] = p
	m.event(p, "会话", "请求线路 "+p.Line+" · "+source, 0, 0)
	return v, p.Session, true
}
func (m *Monitor) find(session string) *Playing {
	for _, p := range m.sessions {
		if p.Session == session {
			return p
		}
	}
	return nil
}
func (m *Monitor) playlist(session, msg string, code int, ms int64) {
	if session == "" {
		return
	}
	m.Lock()
	defer m.Unlock()
	if p := m.find(session); p != nil {
		m.event(p, "清单", msg, code, ms)
	}
}

func (s *Service) sample(session, k string, x Metric, errText string) {
	if session == "" {
		return
	}
	m := &s.monitor
	m.Lock()
	defer m.Unlock()
	p := m.find(session)
	if p == nil || p.selected != k {
		return
	}
	if errText == "客户端断开" {
		m.event(p, "分片", errText, 499, x.Down)
		return
	}
	x.At = now()
	x.Line = p.Line
	x.OK = errText == ""
	p.Last = x.At
	p.Bytes += x.Size
	if len(p.Metrics) >= 600 {
		p.Metrics = slices.Clone(p.Metrics[60:])
	}
	p.Metrics = append(p.Metrics, x)
	if !x.OK {
		m.event(p, "分片", errText, 502, x.Up)
		return
	}
	p.Media = x.At
	if x.Rate > 0 && x.Down < max(500, x.Up/2) {
		slow := x.Rate < 1
		if slow && !p.slow {
			m.event(p, "低速", "上游倍率低于 1×，可能卡顿", 0, x.Up)
		}
		if !slow && p.slow {
			m.event(p, "恢复", "上游倍率恢复至 1× 以上", 200, x.Up)
		}
		p.slow = slow
	}
	msg := fmt.Sprintf("%d KB · 上游 %d ms · 下行写入 %d ms", x.Size/1024, x.Up, x.Down)
	if x.Rate > 0 {
		msg += fmt.Sprintf(" · %.2f×", x.Rate)
	}
	m.event(p, "分片", msg, 200, x.Up+x.Down)
}

type resultWriter struct {
	http.ResponseWriter
	code int
}

func (w *resultWriter) WriteHeader(n int) { w.code = n; w.ResponseWriter.WriteHeader(n) }
func (s *Service) observeRequest(mux http.Handler, w http.ResponseWriter, r *http.Request) {
	k := ""
	id, lib := "", ""
	switch {
	case strings.HasPrefix(r.URL.Path, "/logo/"):
		k = "台标"
		id = strings.TrimSuffix(path.Base(r.URL.Path), ".png")
	case strings.HasPrefix(r.URL.Path, "/library/"):
		k = "订阅"
		lib = strings.TrimSuffix(path.Base(r.URL.Path), path.Ext(r.URL.Path))
	case r.URL.Path == "/list.m3u" || r.URL.Path == "/list.txt" || r.URL.Path == "/guide.xml":
		k = "订阅"
	}
	if k == "" {
		mux.ServeHTTP(w, r)
		return
	}
	if strings.HasSuffix(r.URL.Path, ".xml") {
		k = "节目单"
	}
	begin := time.Now()
	out := &resultWriter{w, 200}
	mux.ServeHTTP(out, r)
	if r.Method == "GET" && r.Header.Get("X-LanIPTV") == "" && r.Header.Get("Sec-Fetch-Dest") != "image" {
		s.monitor.record(Event{Device: s.device(r), Channel: id, Library: lib, Kind: k, Code: out.code, Message: "获取" + k, MS: time.Since(begin).Milliseconds()})
	}
}
func (s *Service) activity(w http.ResponseWriter, r *http.Request) {
	t := now()
	s.RLock()
	q := slices.Clone(s.Queue)
	job := s.Job
	future := s.upcoming(t)
	// Keep task summaries visible even after a large scan fills the event page.
	var recent []Log
	query := r.URL.Query()
	fullLogs := query.Get("logs") == "1"
	if query.Get("task") == "" && query.Get("channel") == "" && query.Get("session") == "" {
		for _, e := range s.Logs {
			if e.Kind == "任务" {
				recent = append(recent, e)
				if len(recent) == 6 {
					break
				}
			}
		}
	}
	var logs []Log
	if r.URL.Query().Get("tasks") == "" && r.URL.Query().Get("session") == "" {
		for _, e := range s.Logs {
			if k := r.URL.Query().Get("channel"); k != "" && k != e.Channel {
				continue
			}
			if k := r.URL.Query().Get("task"); k != "" && k != e.Task {
				continue
			}
			logs = append(logs, e)
			if !fullLogs && len(logs) >= 750 && r.URL.Query().Get("task") == "" {
				break
			}
		}
	}
	s.RUnlock()
	m := &s.monitor
	m.Lock()
	for k, p := range m.sessions {
		if t-p.Last >= 45 {
			m.event(p, "会话", "超过 45 秒未收到请求，会话结束", 0, 0)
			delete(m.sessions, k)
		}
	}
	var a []Playing
	for _, p := range m.sessions {
		if t-p.Last < 45 {
			v := *p
			if p.stalled() {
				v.Signal = "断流"
			} else if len(p.waiting) == 0 && p.Protocol != "HTTP-TS" && (len(p.Metrics) == 0 || t-p.Metrics[len(p.Metrics)-1].At >= 6) {
				v.Signal = "等待请求"
			}
			if r.URL.Query().Get("tasks") == "" {
				v.Metrics = slices.Clone(p.Metrics)
			} else {
				v.Metrics = nil
			}
			a = append(a, v)
		}
	}
	var events []Event
	if r.URL.Query().Get("tasks") == "" && r.URL.Query().Get("task") == "" {
		for i := len(m.events) - 1; i >= 0; i-- {
			e := m.events[i]
			if id := r.URL.Query().Get("channel"); id != "" && e.Channel != id {
				continue
			}
			if session := r.URL.Query().Get("session"); session != "" && e.Session != session {
				continue
			}
			events = append(events, e)
			if !fullLogs && len(events) >= 750 {
				break
			}
		}
	}
	m.Unlock()
	slices.SortFunc(a, func(x, y Playing) int {
		if x.Last == y.Last {
			return strings.Compare(x.Session, y.Session)
		}
		return int(y.Last - x.Last)
	})
	send(w, map[string]any{"Recent": recent, "Logs": logs, "Sessions": a, "Events": events, "Job": job, "Queue": q, "Next": future, "Stamp": t})
}
