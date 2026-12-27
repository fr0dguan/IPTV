package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

func random() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

type Ticket struct {
	URL, ID, Kind, Origin string
	Until                 int64
	Session               string
	Duration              float64
}
type Tickets struct {
	sync.Mutex
	Cache map[string]Ticket
	Salt  string
	Guard chan bool
}

func newTickets() *Tickets {
	return &Tickets{Cache: map[string]Ticket{}, Salt: random(), Guard: make(chan bool, 18)}
}
func (t *Tickets) register(id, u, kind, orig, session string, dur float64) string {
	base, _ := url.Parse(orig)
	if !valid(u) && (base == nil || !trusted(orig, base.Host) || !trusted(u, base.Host)) {
		return "/invalid"
	}
	t.Lock()
	defer t.Unlock()
	if len(t.Cache) > 4000 {
		for k, v := range t.Cache {
			if v.Until < now() {
				delete(t.Cache, k)
			}
		}
	}
	if len(t.Cache) > 20000 {
		return "/expired"
	}
	k := digest(t.Salt+session+id+u+kind+orig) + "." + kind
	t.Cache[k] = Ticket{u, id, kind, orig, now() + 900, session, dur}
	return "/media/" + k
}
func (t *Tickets) rewrite(m List, id, orig, session string) string {
	var b strings.Builder
	var duration float64
	for _, l := range m.Lines {
		if strings.HasPrefix(l, "#EXTINF:") {
			v, _, _ := strings.Cut(l[8:], ",")
			duration, _ = strconv.ParseFloat(v, 64)
			if !(duration > 0 && duration <= 300) {
				duration = 0
			}
		}
		if !strings.HasPrefix(l, "#") {
			kind := "ts"
			if m.Master {
				kind = "m3u8"
			} else if m.Init != "" {
				kind = "m4s"
			} else if strings.Contains(l, ".vtt") {
				kind = "vtt"
			}
			l = t.register(id, abs(m.Base, l), kind, orig, session, duration)
			duration = 0
		} else if strings.Contains(l, "URI=") {
			kind := "m3u8"
			if strings.HasPrefix(l, "#EXT-X-MAP:") {
				kind = "mp4"
			}
			if !(strings.HasPrefix(l, "#EXT-X-MEDIA:") || strings.HasPrefix(l, "#EXT-X-MAP:")) {
				continue
			}
			l = uri.ReplaceAllStringFunc(l, func(x string) string {
				return `URI="` + t.register(id, abs(m.Base, x[5:len(x)-1]), kind, orig, session, 0) + `"`
			})
		} else if !strings.HasPrefix(l, "#EXT") || strings.Contains(l, "://") {
			continue
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}
func (s *Service) play(w http.ResponseWriter, r *http.Request) {
	select {
	case s.tickets.Guard <- true:
		defer func() { <-s.tickets.Guard }()
	default:
		http.Error(w, "busy", 503)
		return
	}
	t := s.tickets
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 32*time.Second)
	defer cancel()
	if strings.HasPrefix(r.URL.Path, "/media/") {
		k := strings.TrimPrefix(r.URL.Path, "/media/")
		t.Lock()
		item, ok := t.Cache[k]
		t.Unlock()
		if !ok || item.Until < now() {
			http.NotFound(w, r)
			return
		}
		ctx = localContext(ctx, item.Origin)
		if item.Kind == "m3u8" {
			m, e := readList(ctx, item.URL)
			if e != nil {
				if r.Context().Err() == nil {
					s.monitor.playlist(item.Session, "子清单故障", 502, 0)
				}
				http.Error(w, "playlist offline", 502)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			fmt.Fprint(w, t.rewrite(m, item.ID, item.Origin, item.Session))
			return
		}
		begin := time.Now()
		var bytes, down int64
		var head []byte
		why := ""
		var wait *upstreamWait
		if r.Method == "GET" && (item.Kind == "ts" || item.Kind == "m4s") {
			wait = s.monitor.watch(item.Session)
			wait.arm()
		}
		defer func() {
			wait.finish()
			if r.Method == "HEAD" || item.Kind != "ts" && item.Kind != "m4s" {
				return
			}
			if r.Context().Err() != nil {
				why = "客户端断开"
			}
			if why == "" && !segmentOK(head, item.Kind == "m4s") {
				why = "分片无有效媒体头"
			}
			up := max(int64(1), time.Since(begin).Milliseconds()-down)
			x := Metric{Size: bytes, Up: up, Down: down, Duration: item.Duration}
			if why == "" && item.Duration > 0 {
				x.Rate = item.Duration * 1000 / float64(up)
			}
			s.sample(item.Session, digest(item.ID+item.Origin), x, why)
		}()
		res, e := get(ctx, item.URL)
		if e != nil {
			why = "上游请求失败"
			if ctx.Err() != nil || strings.Contains(e.Error(), "超时") {
				why = "上游超时"
			}
			http.Error(w, "segment offline", 502)
			return
		}
		defer res.Body.Close()
		if res.ContentLength > 32<<20 {
			why = "分片过大"
			http.Error(w, "oversize", 502)
			return
		}
		typ := map[string]string{"ts": "video/mp2t", "m4s": "video/mp4", "mp4": "video/mp4", "vtt": "text/vtt"}[item.Kind]
		w.Header().Set("Content-Type", typ)
		if res.ContentLength > 0 {
			w.Header().Set("Content-Length", fmt.Sprint(res.ContentLength))
		}
		if r.Method != "HEAD" {
			buf := make([]byte, 32<<10)
			body := io.LimitReader(res.Body, (32<<20)+1)
			for {
				n, er := body.Read(buf)
				wait.pause(n > 0)
				if n > 0 {
					if bytes+int64(n) > 32<<20 {
						why = "分片超限"
						break
					}
					if len(head) < 65536 {
						head = append(head, buf[:min(n, 65536-len(head))]...)
					}
					start := time.Now()
					sent, err := w.Write(buf[:n])
					down += time.Since(start).Milliseconds()
					bytes += int64(sent)
					if err != nil || sent != n {
						why = "客户端断开"
						break
					}
				}
				if er == nil {
					wait.arm()
				}
				if er != nil {
					if er != io.EOF || res.ContentLength > 0 && bytes != res.ContentLength {
						why = "上游传输中断"
					}
					break
				}
			}
			if bytes == 0 && why != "客户端断开" {
				why = "空分片"
				w.Header().Del("Content-Length")
				http.Error(w, "empty segment", 502)
			}
		}
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/live/"), ".m3u8")
	s.RLock()
	requested := id
	var l *Library
	if lib, key, ok := strings.Cut(id, "/"); ok {
		l = s.library(lib)
		requested = key
		id = s.resolveID(key)
		if l == nil || !has(l, id) {
			s.RUnlock()
			http.NotFound(w, r)
			return
		}
	}
	id = s.resolveID(id)
	q := r.URL.Query()
	rank := 1
	if raw := q.Get("rank"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10 {
			s.RUnlock()
			http.Error(w, "Line unavailable", 503)
			return
		}
		rank = n
	}
	rows := s.routes(id, l)
	libID := ""
	track := q.Get("preview") != "1"
	if l != nil {
		libID = l.ID
		if libraryOutput(l.Output).Transport == "direct" {
			track = false
		}
	}
	route := q.Get("route")
	if route != "" && requested != id {
		for _, v := range rows {
			if route == digest(requested+v.URL) {
				route = digest(id + v.URL)
				break
			}
		}
	}
	v, session, ok := s.beginPlay(r, id, libID, rows, rank, route, track)
	ctx = context.WithValue(ctx, policyKey{}, s.Policy)
	s.RUnlock()
	if !ok {
		http.Error(w, "Line unavailable", 503)
		return
	}
	begin := time.Now()
	if v.Protocol == "HTTP-TS" {
		if s.ts.play(ctx, w, v.URL, relayRequest{session, digest(id + v.URL)}) {
			s.watchRelay(v.URL, session)
			return
		}
		if r.Context().Err() == nil {
			s.monitor.playlist(session, "连续 TS 暂不可用", 503, time.Since(begin).Milliseconds())
			http.Error(w, "Stream unavailable", 503)
		}
		return
	}
	sub, done := context.WithTimeout(localContext(ctx, v.URL), 7*time.Second)
	defer done()
	m, err := liveList(sub, v.URL)
	if err != nil {
		if r.Context().Err() == nil {
			s.monitor.playlist(session, "清单加载失败", 503, time.Since(begin).Milliseconds())
			http.Error(w, "Playlist unavailable", 503)
		}
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	s.monitor.playlist(session, "清单加载成功", 200, time.Since(begin).Milliseconds())
	fmt.Fprint(w, t.rewrite(m, id, v.URL, session))
}

// Check packet alignment or ISO BMFF fragments without decoding a second stream.
func segmentOK(b []byte, mp4 bool) bool {
	if mp4 {
		return bytes.Contains(b, []byte("moof"))
	}
	for i := 0; i+376 < len(b); i++ {
		if b[i] == 0x47 && b[i+188] == 0x47 && b[i+376] == 0x47 {
			return true
		}
	}
	return false
}
func liveList(sub context.Context, url string) (List, error) {
	m, e := readList(sub, url)
	// Resolve a simple master without discarding alternate media tracks.
	for depth := 0; e == nil && m.Master && m.AltAudio == "" && depth < 3; depth++ {
		hasMedia := false
		for _, l := range m.Lines {
			if strings.HasPrefix(l, "#EXT-X-MEDIA:") {
				hasMedia = true
			}
		}
		if hasMedia {
			break
		}
		m, e = readList(sub, m.URLs[0])
	}
	return m, e
}
