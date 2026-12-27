package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Share a short rolling window between viewers. Only verified TS inputs enter this relay.
type chunk struct {
	seq  int64
	dur  float64
	data []byte
}
type stream struct {
	progress time.Time
	watchers map[string]relayWatch
	key      string
	last     int64
	parts    []chunk
	ready    chan struct{}
}
type relayWatch struct {
	wait *upstreamWait
	last int64
}
type TSRelay struct {
	sample func(string, string, Metric, string)
	sync.Mutex
	streams map[string]*stream
}

func newRelay() *TSRelay { return &TSRelay{streams: map[string]*stream{}} }

type relayRequest struct {
	session, key string
}

func (t *TSRelay) play(ctx context.Context, w http.ResponseWriter, u string, refs ...relayRequest) bool {
	var ref relayRequest
	if len(refs) > 0 {
		ref = refs[0]
	}
	t.Lock()
	v := t.streams[u]
	if v == nil {
		if len(t.streams) >= 4 {
			t.Unlock()
			return false
		}
		v = &stream{progress: time.Now(), watchers: map[string]relayWatch{}, key: random()[:24], ready: make(chan struct{}), last: now()}
		t.streams[u] = v
		go t.receive(v, u, policyFor(ctx))
	}
	v.last = now()
	limit := 12 * time.Second
	first := v.progress
	t.Unlock()
	wait := time.NewTimer(max(0, limit-time.Since(first)))
	defer wait.Stop()
ready:
	for {
		select {
		case <-v.ready:
			break ready
		case <-ctx.Done():
			return false
		case <-wait.C:
			t.Lock()
			left := limit - time.Since(v.progress)
			t.Unlock()
			if left <= 0 {
				return false
			}
			wait.Reset(left)
		}

	}
	t.Lock()
	defer t.Unlock()
	if len(v.parts) == 0 || t.streams[u] != v || time.Since(v.progress) >= limit {
		return false
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	fmt.Fprintf(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:6\n#EXT-X-MEDIA-SEQUENCE:%d\n", v.parts[0].seq)
	suffix := ""
	if ref.session != "" {
		suffix = "?s=" + ref.session + "&k=" + ref.key
	}
	for _, p := range v.parts {
		fmt.Fprintf(w, "#EXTINF:%.3f,\n/ts/%s/%d.ts%s\n", p.dur, v.key, p.seq, suffix)
	}
	return true
}
func (t *TSRelay) receive(v *stream, u string, p Policy) {
	ctx, stop := context.WithCancel(context.WithValue(localContext(context.Background(), u), policyKey{}, p))
	defer stop()
	var once sync.Once
	signal := func() { once.Do(func() { close(v.ready) }) }
	defer func() {
		t.Lock()
		delete(t.streams, u)
		t.Unlock()
		for _, w := range v.watchers {
			w.wait.finish()
		}
		signal()
	}()
	timer := time.AfterFunc(15*time.Second, stop)
	defer timer.Stop()
	res, e := get(ctx, u)
	if e != nil {
		return
	}
	defer res.Body.Close()
	seq := time.Now().UnixMilli()
	start := time.Now()
	var part []byte
	filled := 0
	buf := make([]byte, 188*100)
	for {
		n, e := res.Body.Read(buf[filled:])
		if n > 0 {
			timer.Reset(12 * time.Second)
			t.Lock()
			v.progress = time.Now()
			for id, w := range v.watchers {
				if now()-w.last > 24 {
					w.wait.finish()
					delete(v.watchers, id)
					continue
				}
				w.wait.pause(true)
				w.wait.arm()
			}
			t.Unlock()
			filled += n
		}
		if e != nil {
			return
		}
		if filled < len(buf) {
			continue
		}
		n = filled
		filled = 0
		if buf[0] != 0x47 {
			return
		}
		part = append(part, buf[:n]...)
		dur := time.Since(start).Seconds()
		if dur < 2 && len(part) < 4<<20 {
			continue
		}
		if dur > 6 || dur < .12 {
			return
		}
		t.Lock()
		if now()-v.last > 24 {
			t.Unlock()
			return
		}
		v.parts = append(v.parts, chunk{seq, dur, part})
		if len(v.parts) > 6 {
			v.parts[0] = chunk{}
			v.parts = v.parts[1:]
		}
		if len(v.parts) >= 2 {
			signal()
		}
		t.Unlock()
		part = nil
		seq++
		start = time.Now()
	}
}
func (t *TSRelay) serve(w http.ResponseWriter, r *http.Request) {
	key, n, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/ts/"), "/")
	seq, _ := strconv.ParseInt(strings.TrimSuffix(n, ".ts"), 10, 64)
	var b []byte
	t.Lock()
	for _, v := range t.streams {
		if v.key == key {
			for _, c := range v.parts {
				if c.seq == seq {
					b = c.data
				}
			}
		}
	}
	t.Unlock()
	if len(b) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	start := time.Now()
	size, e := w.Write(b)
	if r.Method == "GET" && t.sample != nil {
		why := ""
		if e != nil {
			why = "客户端断开"
		}
		t.sample(r.URL.Query().Get("s"), r.URL.Query().Get("k"), Metric{Size: int64(size), Down: time.Since(start).Milliseconds()}, why)
	}
}

// Each viewer observes the shared input without controlling its lifetime.
func (s *Service) watchRelay(url, session string) {
	if session == "" {
		return
	}
	t := s.ts
	t.Lock()
	defer t.Unlock()
	v := t.streams[url]
	if v == nil {
		return
	}
	if w, ok := v.watchers[session]; ok {
		w.last = now()
		v.watchers[session] = w
	} else if wait := s.monitor.watch(session); wait != nil {
		v.watchers[session] = relayWatch{wait, now()}
		wait.arm()
	}
}
