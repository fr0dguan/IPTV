package main

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

type Plan struct {
	On        bool
	Kind      string
	Times     []string
	Days      []int
	Minutes   int
	Libraries []string
}
type Plans struct {
	Sources, Guide, Check, Mine Plan
	Bundle, FocusOn             bool
	Every, Retry                int
	Inherit                     []string
}
type Protection struct{ Hold bool }

type RequestJob struct {
	Mode, ID string
	Force    bool
}
type Occurrence struct {
	Mode, ID string
	At       int64
}

func normalPeriod(p Policy) int {
	if p.Schedule != nil {
		return p.Schedule.Every
	}
	return 30
}
func retryPeriod(p Policy) int {
	if p.Schedule != nil {
		return p.Schedule.Retry
	}
	return 10
}
func (s *Service) plans() Plans {
	if p := s.Policy.Schedule; p != nil {
		return *p
	}
	daily := func(on bool, t ...string) Plan { return Plan{On: on, Kind: "daily", Times: t, Minutes: 60} }
	return Plans{Sources: daily(false, "06:00"), Guide: daily(s.Policy.GuideAuto, s.Policy.GuideTime), Check: daily(s.Policy.Auto, s.Settings.Times...), Mine: daily(false, "18:30"), Bundle: true, FocusOn: s.Policy.Auto, Every: 30, Retry: 10}
}
func (p Plans) list() map[string]Plan {
	return map[string]Plan{"sources": p.Sources, "guide": p.Guide, "check": p.Check, "mine": p.Mine}
}
func validatePlans(p Policy) error {
	a := p.Schedule
	if a == nil {
		return nil
	}
	if min(a.Every, a.Retry) < 1 || max(a.Every, a.Retry) > 10080 {
		return fmt.Errorf("复检间隔应为 1 到 10080 分钟")
	}
	for _, q := range a.list() {
		if q.Kind == "interval" {
			if q.Minutes < 1 || q.Minutes > 10080 {
				return fmt.Errorf("间隔应为 1 到 10080 分钟")
			}
			continue
		}
		if q.Kind != "daily" && q.Kind != "weekly" || q.Kind == "weekly" && len(q.Days) == 0 || len(q.Times) == 0 || len(q.Times) > 12 {
			return fmt.Errorf("请检查计划的日期和每天 1–12 个时刻")
		}
		for _, d := range q.Days {
			if d < 0 || d > 6 {
				return fmt.Errorf("星期无效")
			}
		}
		for i, t := range q.Times {
			if slices.Contains(q.Times[:i], t) {
				return fmt.Errorf("同一任务的执行时刻不能重复")
			}
			if _, err := time.Parse("15:04", t); err != nil || len(t) != 5 {
				return fmt.Errorf("时间格式应为 08:15")
			}
		}
	}
	return nil
}

// Calendar slots are in Beijing time. Interval plans start when saved.
func (p Plan) next(after int64) int64 {
	if !p.On {
		return 0
	}
	if p.Kind == "interval" {
		return after + int64(p.Minutes)*60
	}
	t := time.Unix(after, 0).In(tz)
	for j := 0; j <= 7; j++ {
		d := t.AddDate(0, 0, j)
		if p.Kind == "weekly" && !slices.Contains(p.Days, int(d.Weekday())) {
			continue
		}
		first := int64(0)
		for _, v := range p.Times {
			c, e := time.Parse("15:04", v)
			if e != nil {
				continue
			}
			u := time.Date(d.Year(), d.Month(), d.Day(), c.Hour(), c.Minute(), 0, 0, tz).Unix()
			if u > after && (first == 0 || u < first) {
				first = u
			}
		}
		if first > 0 {
			return first
		}
	}
	return 0
}
func (s *Service) resetSlots(next *Plans, t time.Time) {
	if next == nil {
		return
	}
	old := s.plans().list()
	for k, p := range next.list() {
		if !reflect.DeepEqual(old[k], p) || s.PlanSlots[k] == 0 {
			s.PlanSlots[k] = t.Unix()
		}
	}
}
func (s *Service) upcoming(stamp int64) []Occurrence {
	var a []Occurrence
	plans := s.plans()
	for k, p := range plans.list() {
		last := s.PlanSlots[k]
		if last == 0 {
			last = stamp
		}
		if k == "check" && plans.Bundle {
			k = "full"
		}
		for i := 0; i < 1442; i++ {
			last = p.next(last)
			if last == 0 {
				break
			}
			// Show a single overdue run, then use the same interval anchor as tick.
			a = append(a, Occurrence{k, strings.Join(p.Libraries, ","), max(last, stamp)})
			if last > stamp+86400 {
				break
			}
			if last < stamp {
				if p.Kind == "interval" && p.Minutes > 0 {
					last = stamp - (stamp-last)%(int64(p.Minutes)*60)
				} else {
					last = stamp
				}
			}
		}
	}
	if plans.FocusOn {
		for _, w := range s.Policy.Focus {
			if s.excluded[w.ID] != "" || s.testing[w.ID] {
				continue
			}
			r := s.Records[w.ID]
			d := w.Every
			if len(r.Routes) == 0 {
				d = w.Retry
			}
			a = append(a, Occurrence{"quick", w.ID, max(stamp, r.Checked+int64(d)*60)})
		}
	}
	slices.SortFunc(a, func(x, y Occurrence) int {
		if x.At != y.At {
			return int(x.At - y.At)
		}
		order := []string{"full", "sources", "guide", "check", "mine", "quick"}
		return slices.Index(order, x.Mode) - slices.Index(order, y.Mode)
	})
	return a
}
func (s *Service) submit(mode, id string, force bool) bool {
	s.Lock()
	defer s.Unlock()
	if s.Job.Paused && force && mode == s.Job.Mode && id == s.Job.Target {
		s.Job.Force = true
		return true
	}
	if !s.Job.Running && len(s.Queue) == 0 {
		return s.launch(mode, id, force)
	}
	if len(s.Queue) >= 40 {
		return false
	}
	s.enqueue(RequestJob{mode, id, force})
	s.pump()
	s.save()
	return true
}
func (s *Service) enqueue(r RequestJob) {
	for i, x := range s.Queue {
		if x.Mode == r.Mode && x.ID == r.ID {
			s.Queue[i].Force = x.Force || r.Force
			return
		}
	}
	s.Queue = append(s.Queue, r)
}
func (s *Service) pump() {
	if s.Job.Running || len(s.Queue) == 0 {
		return
	}
	r := s.Queue[0]
	s.Queue = s.Queue[1:]
	s.launch(r.Mode, r.ID, r.Force)
	s.save()
}
func (s *Service) tick(t time.Time, first bool) {
	s.Lock()
	defer s.Unlock()
	p := s.plans()
	ts := t.Unix()
	due := map[string]bool{}
	changed := s.pruneLogs(ts)
	cutoff := s.logCutoff(ts)
	s.monitor.Lock()
	s.monitor.events = slices.DeleteFunc(s.monitor.events, func(e Event) bool { return e.At < cutoff })
	s.monitor.Unlock()
	for k, q := range p.list() {
		last := s.PlanSlots[k]
		if last == 0 {
			last = ts
			if s.Policy.Schedule == nil {
				if k == "guide" && s.GuideSlot != "" && s.GuideSlot != slot(t, q.Times) || k == "check" && s.Slot != "" && s.Slot != slot(t, q.Times) {
					last = ts - 86400
				}
			}
			s.PlanSlots[k] = last
			changed = true
		}
		if at := q.next(last); at != 0 && at <= ts {
			due[k] = true
			changed = true
			if q.Kind == "interval" {
				s.PlanSlots[k] = ts - (ts-last)%(int64(q.Minutes)*60)
			} else {
				s.PlanSlots[k] = ts
			}
		}
	}
	full := first && s.Policy.Startup || due["check"] && p.Bundle
	if full || due["check"] {
		s.Slot = slot(t, s.Settings.Times)
	}
	if full || due["guide"] {
		s.GuideSlot = slot(t, []string{s.Policy.GuideTime})
	}
	if full || due["check"] && due["sources"] && due["guide"] {
		if len(due) > 1 {
			s.log(Log{Kind: "计划", Name: "全量更新", Message: "同批来源、节目单和检测已合并，重叠频道仅检测一次"})
		}
		s.Queue = slices.DeleteFunc(s.Queue, func(j RequestJob) bool {
			return !j.Force && slices.Contains([]string{"check", "mine", "quick", "guide", "sources"}, j.Mode)
		})
		s.enqueue(RequestJob{Mode: "full"})
	} else {
		if due["mine"] && due["check"] {
			s.log(Log{Kind: "计划", Name: "检测全部频道", Message: "已合并同批频道库检测"})
		}
		for _, k := range []string{"sources", "guide", "check", "mine"} {
			if due[k] && !(k == "mine" && due["check"]) {
				s.enqueue(RequestJob{Mode: k, ID: strings.Join(p.list()[k].Libraries, ",")})
			}
		}
		if p.FocusOn && !s.Job.Running && len(s.Queue) == 0 {
			if ids := s.dueFocus(); len(ids) > 0 {
				s.enqueue(RequestJob{Mode: "quick", ID: strings.Join(ids, ",")})
			}
		}
	}
	if changed {
		s.save()
	}
	s.pump()
}
func (s *Service) scheduler() {
	for first := true; ; first = false {
		s.tick(time.Now().In(tz), first)
		time.Sleep(10 * time.Second)
	}
}

// A paused job owns its pending policy. Guide refreshes can use the idle slot.
func (s *Service) waitPlayback(ctx context.Context) bool {
	for ctx.Err() == nil {
		s.Lock()
		paused := s.Policy.Protection.Hold && !s.Job.Force && s.Job.Mode != "guide" && s.monitor.active(now())
		s.Job.Paused = paused
		var guide bool
		var only []string
		if paused && !s.guideSlotBusy {
			for i, q := range s.Queue {
				if q.Mode == "guide" || q.Mode == "batch" && s.guidesOnlyLocked(strings.Split(q.ID, ",")) {
					if q.Mode == "batch" {
						only = strings.Split(q.ID, ",")
					}
					s.Queue = slices.Delete(s.Queue, i, i+1)
					guide = true
					s.guideSlotBusy = true
					break
				}
			}
		}
		s.Unlock()
		if !paused {
			return true
		}
		if guide {
			s.refreshInputs(ctx, true, only)
			s.Lock()
			s.guideSlotBusy = false
			s.Unlock()
			continue
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	return false
}
func (s *Service) onlyGuides(ids []string) bool {
	s.RLock()
	defer s.RUnlock()
	return s.guidesOnlyLocked(ids)
}
func (s *Service) guidesOnlyLocked(ids []string) bool {
	for _, id := range ids {
		if o := s.input(id); o == nil || !o.Guide {
			return false
		}
	}
	return true
}
