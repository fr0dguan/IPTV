package main

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Hit struct {
	At int64
	OK bool
}

func (p Policy) forID(id string) Policy {
	for _, w := range p.Focus {
		if w.ID == id {
			p.Diverse = w.Diverse
			p.Keep = w.Keep
			p.Strict = !w.Loose
			if w.Min > 0 {
				p.Min = w.Min
			}
			break
		}
	}
	return p
}
func (p Policy) quality(a Sample, ok, total int) string {
	if a.Height == 0 && !p.Unknown || a.Codec == "" && !p.Unknown || p.FPS > 0 && a.FPS == 0 && !p.Unknown {
		return "参数未知"
	}
	if a.Height > 0 && (a.Height < p.Min || p.Max > 0 && a.Height > p.Max) {
		return "分辨率"
	}
	if a.FPS > 0 && a.FPS < float64(p.FPS) {
		return "帧率"
	}
	if p.NoInterlace && a.Interlaced {
		return "隔行"
	}
	if a.Codec != "" && !slices.Contains(p.Codecs, a.Codec) {
		return "编码"
	}
	if p.Latency > 0 && a.Latency > int64(p.Latency) {
		return "延迟"
	}
	if a.Speed < p.Speed {
		return "速度"
	}
	if a.Rate > 0 && a.Rate < p.Rate {
		return "实时倍率"
	}
	if total > 0 && ok*100 < total*p.Success {
		return "历史成功率"
	}
	return ""
}
func (s *Service) ranked(id string, rows []Route) []Route {
	p := s.Policy.forID(id)
	var a []Route
	for _, r := range rows {
		key := digest(id + r.URL)
		if s.Disabled[key] {
			continue
		}
		if r.Protocol != "" && !slices.Contains(p.Protocols, r.Protocol) {
			continue
		}
		if r.IP != "" && p.IP != "全部" && r.IP != p.IP {
			continue
		}
		r.Slow = p.quality(r.Sample, r.OK, r.Total)
		if r.Slow != "" && p.Strict {
			continue
		}
		weight := 100.
		v := 35*(float64(r.OK)+1)/(float64(r.Total)+2) + 15*math.Min(1, math.Log1p(r.Speed)/math.Log(26)) + 10/(1+float64(r.Latency)/800)
		if r.Rate > 0 {
			v += 25 * math.Min(1, r.Rate/1.6)
		} else {
			weight -= 25
		}
		if r.Height > 0 {
			v += 8 * math.Min(1, float64(r.Height)/float64(max(1, p.Target)))
		} else {
			weight -= 8
		}
		if r.Codec == p.Preferred {
			v += 2
		} else if r.Codec == "" {
			weight -= 2
		}
		if o := s.input(r.Source); o != nil {
			v += float64(priority(*o)) * 2
			if p.Operator != "" && strings.Contains(o.Name+o.Note+r.URL, p.Operator) {
				v++
			}
		}
		r.Score = math.Round(v*1000/weight) / 10
		a = append(a, r)
	}
	old := ""
	if last := s.Records[id].Routes; len(last) > 0 {
		old = last[0].URL
	}
	value := func(r Route) float64 {
		v := r.Score
		if r.URL == old {
			v += 3
		}
		if r.Slow != "" {
			v -= 120
		}
		if s.Pin[id] == digest(id+r.URL) {
			v += 300
		}
		return v
	}
	sort.SliceStable(a, func(i, j int) bool { return value(a[i]) > value(a[j]) })
	hosts := map[string]int{}
	var head, tail []Route
	for _, r := range a {
		h := host(r.URL)
		hosts[h]++
		if p.PerHost > 0 && hosts[h] > p.PerHost {
			continue
		}
		if p.Diverse && hosts[h] > 1 {
			tail = append(tail, r)
		} else {
			head = append(head, r)
		}
	}
	a = append(head, tail...)
	sort.SliceStable(a, func(i, j int) bool { return a[i].Slow == "" && a[j].Slow != "" && s.Pin[id] != digest(id+a[j].URL) })
	return a[:min(len(a), p.Keep)]
}
func (s *Service) routes(id string, l *Library) []Route {
	if s.excluded[id] != "" {
		return nil
	}
	var rows []Route
	for _, r := range s.Records[id].Routes {
		if s.Disabled[digest(id+r.URL)] {
			continue
		}
		if l != nil && l.Override {
			bad := r.Height < l.Min || r.FPS < float64(l.FPS) || l.Codec != "" && l.Codec != r.Codec
			if bad {
				if l.Strict {
					continue
				}
				r.Slow = "低于频道库要求"
			}
		}
		rows = append(rows, r)
	}
	if l != nil && l.Override {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Slow == "" && rows[j].Slow != "" })
	}
	return rows
}
func (s *Service) state(id string, rows []Route) string {
	switch {
	case s.excluded[id] != "":
		return "已过滤"
	case s.testing[id]:
		return "检测中"
	case len(s.Pool[id]) == 0:
		return "缺源"
	case now()-s.Records[id].Checked > 86400:
		return "待检测"
	case len(rows) == 0:
		return "不可用"
	case rows[0].Slow != "":
		return "偏慢"
	}
	return "可用"
}
func (s *Service) candidates(id string) []Candidate {
	a := slices.Clone(s.Pool[id])
	p := s.Policy
	rank := map[string]int{}
	for i, r := range s.Records[id].Routes {
		rank[r.URL] = 20 - i
	}
	for _, c := range a {
		if digest(id+c.URL) == s.Pin[id] {
			rank[c.URL] += 100
		}
		if o := s.input(c.Source); o != nil {
			rank[c.URL] += priority(*o) * 2
			if p.Operator != "" && strings.Contains(o.Name+o.Note+c.URL, p.Operator) {
				rank[c.URL]++
			}
		}
	}
	sort.SliceStable(a, func(i, j int) bool { return rank[a[i].URL] > rank[a[j].URL] })
	a = slices.DeleteFunc(a, func(c Candidate) bool { return s.Disabled[digest(id+c.URL)] })
	if p.Limit > 0 && len(a) > p.Limit {
		a = a[:p.Limit]
	}
	return a
}
func (s *Service) test(ctx context.Context, id string, all bool) {
	s.Lock()
	if s.testing[id] {
		s.Unlock()
		return
	}
	s.testing[id] = true
	p := s.Policy.forID(id)
	old := s.Records[id]
	order := s.candidates(id)
	s.Unlock()
	defer func() { s.Lock(); delete(s.testing, id); s.Unlock() }()
	rec := Record{LastGood: old.LastGood, Failures: map[string]int{}}
	var used int64
	tested := map[string]bool{}
	for _, c := range order {
		if !s.waitPlayback(ctx) {
			break
		}
		if ctx.Err() != nil {
			break
		}
		key := digest(id + c.URL)
		s.RLock()
		h := s.History[key]
		h.Hits = slices.Clone(h.Hits)
		s.RUnlock()
		sub, stop := context.WithTimeout(context.WithValue(ctx, policyKey{}, p), time.Duration(p.Timeout)*time.Second)
		var a Sample
		var e error
		prevBytes := used
		for i := 0; i <= p.Retries; i++ {
			a, e = check(sub, c.URL, h.Sig)
			used += a.Bytes
			if e == nil || sub.Err() != nil || strings.HasPrefix(e.Error(), "HTTP 4") || e.Error() == "已结束或点播" || e.Error() == "加密节目" {
				break
			}
		}
		stop()
		if ctx.Err() != nil {
			break
		}
		h.At = now()
		h.Hits = append(h.Hits, Hit{now(), e == nil})
		h.Hits = slices.DeleteFunc(h.Hits, func(x Hit) bool { return x.At < now()-86400*int64(p.Window) })
		h.Total = len(h.Hits)
		h.OK = 0
		for _, x := range h.Hits {
			if x.OK {
				h.OK++
			}
		}
		rec.Tried++
		tested[c.URL] = true
		h.Error = ""
		if e == nil {
			h.Sig = a.Sig
			rec.LastGood = now()
			if why := p.quality(a, h.OK, h.Total); why != "" && p.Strict {
				h.Error = why
			} else {
				rec.Routes = append(rec.Routes, Route{c, a, h.OK, h.Total, 0, now()})
			}
		} else {
			h.Error = e.Error()
		}
		if h.Error != "" {
			rec.Failures[h.Error]++
		}
		s.Lock()
		s.History[key] = h
		s.Job.Done++
		s.Job.Bytes += used - prevBytes
		if h.Error == "" {
			s.Job.Pass++
			// Publish new passes immediately while preserving old, untested fallbacks.
			partial := rec
			partial.Checked = now()
			partial.Failures = nil
			partial.Routes = slices.Clone(rec.Routes)
			for _, r := range old.Routes {
				if !tested[r.URL] && r.At > now()-86400 {
					partial.Routes = append(partial.Routes, r)
				}
			}
			partial.Routes = s.ranked(id, partial.Routes)
			s.Records[id] = partial
		}
		s.Unlock()
		if !all && e == nil && h.Error == "" && p.quality(a, h.OK, h.Total) == "" {
			break
		}
	}
	if len(tested) == 0 && ctx.Err() != nil {
		return
	}
	s.Lock()
	defer s.Unlock()
	if rec.Tried < len(order) {
		for _, r := range old.Routes {
			if !tested[r.URL] && r.At > now()-86400 {
				rec.Routes = append(rec.Routes, r)
			}
		}
		if ctx.Err() == nil {
			s.Job.Total -= len(order) - rec.Tried
		}
	}
	n := rec.Tried
	for _, v := range rec.Failures {
		n -= v
	}
	rec.Routes = s.ranked(id, rec.Routes)
	rec.Checked = now()
	s.Records[id] = rec
	pt := Point{At: now(), OK: n, Total: rec.Tried, Bytes: used}
	if len(rec.Routes) > 0 {
		pt.Speed = rec.Routes[0].Speed
		if len(old.Routes) == 0 {
			pt.Change = "恢复可用"
		} else if old.Routes[0].URL != rec.Routes[0].URL {
			pt.Change = "切换首选"
		}
	} else if len(old.Routes) > 0 {
		pt.Change = "全部失效"
	}
	if rec.Tried > 0 {
		s.Points[id] = slices.DeleteFunc(append(s.Points[id], pt), func(x Point) bool { return x.At < now()-86400*int64(p.Days) })
	}
	if rec.Tried > 0 || pt.Change != "" {
		msg := pt.Change
		if msg == "" {
			msg = "检测完成"
		}
		for why, count := range rec.Failures {
			msg += fmt.Sprintf(" · %s × %d", why, count)
			if len(msg) > 240 {
				break
			}
		}
		s.log(Log{Channel: id, Kind: "频道", Name: s.info(id).Name, Message: msg, Done: rec.Tried, Pass: n, Bytes: used})
	}
	if id == "jade" {
		s.LastJade = rec.Checked
	}
}
func (s *Service) dueFocus() []string {
	var ids []string
	for _, w := range s.Policy.Focus {
		r := s.Records[w.ID]
		d := w.Every
		if len(r.Routes) == 0 {
			d = w.Retry
		}
		if !s.testing[w.ID] && s.excluded[w.ID] == "" && now()-r.Checked >= int64(d)*60 {
			ids = append(ids, w.ID)
		}
	}
	return ids
}
func (s *Service) start(mode, id string) bool {
	s.Lock()
	defer s.Unlock()
	return s.startLocked(mode, id)
}
func (s *Service) startLocked(mode, id string) bool { return s.launch(mode, id, false) }
func (s *Service) launch(mode, id string, force bool) bool {
	if s.Job.Running {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.Job = Job{Key: random()[:12], Target: id, Force: force, Mode: mode, Running: true, Title: "准备检测", Started: now()}
	workers := s.Policy.Workers
	auto := s.plans().FocusOn
	go func() {
		defer func() {
			s.Lock()
			defer s.Unlock()
			if ctx.Err() != nil {
				s.Job.Title = "已停止"
			} else {
				s.Job.Title = "已完成"
				if s.Job.SourceFailures > 0 {
					s.Job.Title += fmt.Sprintf(" · %d 个来源更新失败", s.Job.SourceFailures)
				}
				if s.Job.Done > s.Job.Pass {
					s.Job.Title += fmt.Sprintf(" · %d 条线路未通过", s.Job.Done-s.Job.Pass)
				}
				if mode == "full" {
					s.LastFull = now()
				}
			}
			s.Job.Ended = now()
			s.Job.Running = false
			s.Job.Paused = false
			s.cancel = nil
			cancel()
			for k, h := range s.History {
				if h.At < now()-86400*int64(s.Policy.Retention) {
					delete(s.History, k)
				}
			}
			for id, pts := range s.Points {
				pts = slices.DeleteFunc(pts, func(p Point) bool { return p.At < now()-86400*int64(s.Policy.Days) })
				if len(pts) == 0 {
					delete(s.Points, id)
				} else {
					s.Points[id] = pts
				}
			}
			s.log(Log{Task: s.Job.Key, Mode: mode, Target: id, Kind: "任务", Name: tasks[mode], Message: fmt.Sprintf("%s · %d 秒", s.Job.Title, s.Job.Ended-s.Job.Started), Done: s.Job.Done, Pass: s.Job.Pass, Bytes: s.Job.Bytes})
			s.finishPreferences()
			s.pump()
			s.save()
		}()
		title := func(v string) {
			s.Lock()
			s.Job.Title = v
			s.log(Log{Kind: "步骤", Name: tasks[mode], Message: v})
			s.Unlock()
		}
		var only []string
		if mode == "batch" {
			only = strings.Split(id, ",")
		}
		// A guide refresh does not compete with the video probes.
		s.RLock()
		guideFirst := mode == "full" && !force && s.Policy.Protection.Hold && s.monitor.active(now())
		s.RUnlock()
		if guideFirst {
			title("更新节目单")
			s.refreshInputs(ctx, true, nil)
		}
		if mode == "full" || mode == "sources" || mode == "batch" {
			if mode != "batch" || !s.onlyGuides(only) {
				if !s.waitPlayback(ctx) {
					return
				}
			}
			title("更新直播源")
			s.refreshInputs(ctx, false, only)
		}
		if ctx.Err() != nil {
			return
		}

		if mode == "full" && !guideFirst || mode == "guide" || mode == "batch" {
			title("更新节目单")
			s.refreshInputs(ctx, true, only)
		}
		if ctx.Err() != nil {
			return
		}
		if mode == "sources" || mode == "guide" {
			return
		}
		s.Lock()
		var ids []string
		seen := map[string]bool{}
		push := func(k string) {
			if !seen[k] && s.info(k).ID != "" && s.excluded[k] == "" {
				seen[k] = true
				ids = append(ids, k)
				s.Job.Total += len(s.candidates(k))
			}
		}
		switch mode {
		case "one":
			push(id)
		case "quick":
			for _, k := range strings.Split(id, ",") {
				push(k)
			}
		case "batch", "import":
			for _, k := range s.order {
				for _, v := range strings.Split(id, ",") {
					if slices.Contains(s.owners[k], v) {
						push(k)
					}
				}
			}
		case "mine":
			for _, l := range s.Libraries {
				if id == "" || slices.Contains(strings.Split(id, ","), l.ID) {
					for _, v := range l.Items {
						push(v.ID)
					}
				}
			}
		case "library":
			if l := s.library(id); l != nil {
				for _, v := range l.Items {
					push(v.ID)
				}
			}
		default:
			if mode != "selected" {
				for _, w := range s.Policy.Focus {
					push(w.ID)
				}
			}
			if mode != "focus" {
				for _, l := range s.Libraries {
					for _, v := range l.Items {
						push(v.ID)
					}
				}
				if mode != "selected" {
					for _, k := range s.order {
						if len(s.Pool[k]) > 0 {
							push(k)
						}
					}
				}
			}
		}
		s.Job.Title = "检测线路"
		s.log(Log{Kind: "步骤", Name: tasks[mode], Message: fmt.Sprintf("检测 %d 个频道 · %d 条候选", len(ids), s.Job.Total)})
		s.Unlock()
		sem := make(chan bool, workers)
		var wg sync.WaitGroup
		finished := make(chan bool)
		var monitor sync.WaitGroup
		if mode == "full" && workers > 1 && auto {
			monitor.Add(1)
			go func() {
				defer monitor.Done()
				for {
					select {
					case <-finished:
						return
					case <-ctx.Done():
						return
					case <-time.After(time.Minute):
						s.RLock()
						due := s.dueFocus()
						if s.Job.Paused {
							due = nil
						}
						s.RUnlock()
						for _, k := range due {
							select {
							case <-finished:
								return
							case <-ctx.Done():
								return
							case sem <- true:
							}
							s.Lock()
							s.Job.Total += len(s.candidates(k))
							s.Unlock()
							s.test(ctx, k, false)
							<-sem
						}
					}
				}
			}()
		}
		for i, k := range ids {
			if !s.waitPlayback(ctx) {
				break
			}
			if ctx.Err() != nil {
				break
			}
			sem <- true
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				s.test(ctx, k, mode != "quick")
				if i%20 == 0 {
					s.Lock()
					s.save()
					s.Unlock()
				}
			}()
		}
		wg.Wait()
		close(finished)
		monitor.Wait()
		if mode == "quick" && ctx.Err() == nil {
			var failed []string
			s.RLock()
			for _, k := range ids {
				if len(s.Records[k].Routes) == 0 {
					failed = append(failed, k)
				}
			}
			s.RUnlock()
			if len(failed) > 0 {
				if !s.waitPlayback(ctx) {
					return
				}
				title("重新获取失效频道")
				s.refreshInputs(ctx, false, nil)
				for _, k := range failed {
					s.Lock()
					s.Job.Total += len(s.candidates(k))
					s.Unlock()
					s.test(ctx, k, false)
				}
			}
		}
	}()
	return true
}

var tasks = map[string]string{"mine": "检测我的频道", "full": "全量更新", "check": "仅检测现有线路", "guide": "仅更新节目单", "sources": "仅更新直播源", "one": "单频道检测", "focus": "重点关注", "selected": "已选频道", "library": "频道库检测", "batch": "更新所选来源", "quick": "重点复检", "import": "导入检测"}
