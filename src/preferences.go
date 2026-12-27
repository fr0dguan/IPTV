package main

import (
	"fmt"
	"reflect"
	"slices"
	"time"
)

// The editable copy includes queued changes. Only the scheduler fields may
// change in the live policy while a job owns the candidate and route indexes.
type Preferences struct {
	Policy
	Times []string
	LAN   string
}

func (s *Service) editable() Preferences {
	p := s.Policy
	if s.Pending != nil {
		p = *s.Pending
	}
	return Preferences{p, s.Settings.Times, s.Settings.LAN}
}

// Three-way merge of independent fields. Lists such as Focus are a unit:
// a concurrent edit to the same list must be reviewed, never silently lost.
func mergePreferences(dst, base, next *Preferences) error {
	for _, parts := range [][3]any{{&dst.Policy, &base.Policy, &next.Policy}, {dst, base, next}} {
		d, b, n := reflect.ValueOf(parts[0]).Elem(), reflect.ValueOf(parts[1]).Elem(), reflect.ValueOf(parts[2]).Elem()
		for i := 0; i < d.NumField(); i++ {
			if d.Type().Field(i).Anonymous {
				continue
			}
			old, value, current := b.Field(i).Interface(), n.Field(i).Interface(), d.Field(i).Interface()
			if reflect.DeepEqual(old, value) || reflect.DeepEqual(current, value) {
				continue
			}
			if !reflect.DeepEqual(old, current) {
				return fmt.Errorf("另一窗口已修改相同设置，请刷新后核对")
			}
			d.Field(i).Set(n.Field(i))
		}
	}
	return nil
}

func (s *Service) validatePrefs(p Preferences) error {
	if e := validatePlans(p.Policy); e != nil {
		return e
	}
	if err := validate(p.Policy, p.Times); err != nil {
		return err
	}
	if p.LAN != "" && p.LAN != s.Settings.LAN && !slices.Contains(addresses(), p.LAN) {
		return fmt.Errorf("请选择 NAS 当前的局域网地址")
	}
	for _, w := range p.Focus {
		if s.info(w.ID).ID == "" {
			return fmt.Errorf("重点频道已不存在，请移除后重试")
		}
	}
	return nil
}

// Changes that only affect sampling or retention do not require re-filtering.
func (s *Service) activate(p Policy) {
	old := s.Policy
	old.Profile, old.Workers, old.Connect, old.Timeout, old.Retries = p.Profile, p.Workers, p.Connect, p.Timeout, p.Retries
	old.Retention, old.Days = p.Retention, p.Days
	s.Policy = p
	s.Pending = nil
	s.PendingError = ""
	if !reflect.DeepEqual(old, p) {
		s.rebuild()
	}
}

func (s *Service) finishPreferences() {
	if s.Pending == nil {
		return
	}
	if err := s.validatePrefs(s.editable()); err != nil {
		s.PendingError = err.Error()
		s.log(Log{Kind: "设置", Name: "待应用", Message: err.Error()})
		return
	}
	s.activate(*s.Pending)
	s.log(Log{Kind: "设置", Name: "更新过滤", Message: "已应用待处理设置"})
}

func (s *Service) savePreferences(x Request) (string, string, error) {
	if s.Job.Running && x.Enabled {
		return "", "", fmt.Errorf("任务进行中，请选择「保存」")
	}
	next := Preferences{x.Policy, x.Times, x.LAN}
	if x.Base != nil {
		merged := s.editable()
		if err := mergePreferences(&merged, x.Base, &next); err != nil {
			return "", "", err
		}
		next = merged
	}
	next.Focus = slices.Clone(next.Focus)
	for i, w := range next.Focus {
		next.Focus[i].ID = s.resolveID(w.ID)
	}
	if err := s.validatePrefs(next); err != nil {
		return "", "", err
	}
	for _, w := range next.Focus {
		s.Known[w.ID] = s.info(w.ID)
	}
	t := time.Now().In(tz)
	fullChanged := !slices.Equal(s.Settings.Times, next.Times) || s.Policy.Auto != next.Auto
	guideChanged := s.Policy.GuideTime != next.GuideTime || s.Policy.GuideAuto != next.GuideAuto
	if fullChanged {
		s.Slot = slot(t, next.Times)
	}
	if guideChanged {
		s.GuideSlot = slot(t, []string{next.GuideTime})
	}
	s.resetSlots(next.Schedule, t)
	s.Policy.Schedule = next.Schedule
	s.Policy.Protection = next.Protection
	s.Settings.Times, s.Settings.LAN = next.Times, next.LAN
	s.Policy.Auto, s.Policy.Startup, s.Policy.GuideAuto, s.Policy.GuideTime = next.Auto, next.Startup, next.GuideAuto, next.GuideTime
	msg, run := "已保存", ""
	if fullChanged || guideChanged {
		msg = "更新计划已保存"
	}
	if s.Job.Running {
		s.Pending = nil
		s.PendingError = ""
		if !reflect.DeepEqual(s.Policy, next.Policy) {
			s.Pending = &next.Policy
			msg += " · 检测与过滤更改将在本次任务结束后应用"
		} else {
			msg += " · 当前任务继续"
		}
	} else {
		s.activate(next.Policy)
		if x.Enabled {
			run = "full"
		}
	}
	return msg, run, nil
}
