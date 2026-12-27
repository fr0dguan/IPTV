package main

import (
	"sync"
	"time"
)

// Observe gaps only while waiting for upstream bytes. The timer never
// interrupts a transfer and never counts time spent writing to the player.
type upstreamWait struct {
	sync.Mutex
	monitor        *Monitor
	session        string
	timer          *time.Timer
	since          time.Time
	closed, warned bool
}

func (m *Monitor) watch(session string) *upstreamWait {
	if session == "" {
		return nil
	}
	m.Lock()
	defer m.Unlock()
	p := m.find(session)
	if p == nil {
		return nil
	}
	w := &upstreamWait{monitor: m, session: session}
	if p.waiting == nil {
		p.waiting = make(map[*upstreamWait]bool)
	}
	p.waiting[w] = false
	return w
}
func (p *Playing) stalled() bool {
	for _, waiting := range p.waiting {
		if waiting {
			return true
		}
	}
	return false
}

const gapWarning = 3 * time.Second

func (w *upstreamWait) arm() {
	if w == nil {
		return
	}
	w.Lock()
	defer w.Unlock()
	if w.closed {
		return
	}
	w.since = time.Now()
	if w.timer == nil {
		w.timer = time.AfterFunc(gapWarning, w.check)
	} else {
		w.timer.Reset(gapWarning)
	}
}
func (w *upstreamWait) check() {
	w.Lock()
	defer w.Unlock()
	if w.closed || w.since.IsZero() {
		return
	}
	if left := gapWarning - time.Since(w.since); left > 0 {
		w.timer.Reset(left)
		return
	}
	m := w.monitor
	m.Lock()
	defer m.Unlock()
	if p := m.find(w.session); p != nil {
		if !p.stalled() {
			m.event(p, "断流", "等待上游数据已达 3 秒", 0, 0)
		}
		w.warned = true
		p.waiting[w] = true
	}
}
func (w *upstreamWait) pause(progress bool) {
	if w == nil {
		return
	}
	w.Lock()
	defer w.Unlock()
	if w.closed {
		return
	}
	if w.timer != nil {
		w.timer.Stop()
	}
	w.since = time.Time{}
	if progress && w.warned {
		w.warned = false
		m := w.monitor
		m.Lock()
		defer m.Unlock()
		if p := m.find(w.session); p != nil && p.waiting[w] {
			p.waiting[w] = false
			if !p.stalled() {
				m.event(p, "恢复", "上游恢复传输", 200, 0)
			}
		}
	}
}
func (w *upstreamWait) finish() {
	if w == nil {
		return
	}
	w.Lock()
	defer w.Unlock()
	w.closed = true
	if w.timer != nil {
		w.timer.Stop()
	}
	m := w.monitor
	m.Lock()
	defer m.Unlock()
	if p := m.find(w.session); p != nil {
		delete(p.waiting, w)
	}
}
