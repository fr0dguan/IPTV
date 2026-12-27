package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type markStore struct {
	sync.Mutex
	busy  map[string]bool
	retry map[string]int64
}

func normalPNG(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > 3<<20 || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4000000 {
		return nil, fmt.Errorf("需要 3 MB 以内、400 万像素以内的 PNG 或 JPEG")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("图片解码失败")
	}
	if size := max(cfg.Width, cfg.Height); size > 640 {
		small := image.NewNRGBA(image.Rect(0, 0, max(1, cfg.Width*640/size), max(1, cfg.Height*640/size)))
		for y := 0; y < small.Rect.Dy(); y++ {
			for x := 0; x < small.Rect.Dx(); x++ {
				small.Set(x, y, im.At(x*size/640, y*size/640))
			}
		}
		im = small
	}
	var b bytes.Buffer
	err = png.Encode(&b, im)
	return b.Bytes(), err
}

var noMark = func() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 144, 84))
	fill := func(r image.Rectangle, c color.Color) { draw.Draw(im, r, &image.Uniform{c}, image.Point{}, draw.Src) }
	fill(im.Rect, color.RGBA{46, 74, 97, 255})
	fill(image.Rect(36, 15, 108, 61), color.White)
	fill(image.Rect(40, 19, 104, 57), color.RGBA{46, 74, 97, 255})
	fill(image.Rect(54, 67, 90, 71), color.White)
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}()

func (s *Service) markPath(key string) string {
	return filepath.Join(s.data, "mark-"+digest(key)+".png")
}
func (s *Service) markKey(id string) string {
	choice := s.Marks[id]
	if choice == "upload" {
		return digest("user:" + s.markOwner(id))
	}
	if choice != "" && choice != "builtin" {
		return choice
	}
	if urls := s.logoSources[id]; choice == "" && len(urls) > 0 {
		return digest(urls[0])
	}
	return id
}
func (s *Service) markLabel(id string) string {
	choice := s.Marks[id]
	if choice == "upload" {
		return "上传"
	}
	if choice != "builtin" && len(s.logoSources[id]) > 0 {
		return "来源"
	}
	if logos[id] {
		return "内置"
	}
	return "占位图"
}
func (s *Service) putMark(key string, b []byte) error {
	tmp, e := os.CreateTemp(s.data, ".logo-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	err := tmp.Close()
	if e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.markPath(key))
}

// Don't fetch arbitrary client-supplied URLs. Only indexed public source
// images may be fetched, with the normal DNS, size and redirect checks.
func (s *Service) remoteMark(ctx context.Context, u string, wait bool) []byte {
	file := s.markPath(u)
	cached, _ := os.ReadFile(file)
	if st, e := os.Stat(file); e == nil && time.Since(st.ModTime()) < 24*time.Hour {
		return cached
	}
	m := &s.marks
	m.Lock()
	if m.busy == nil {
		m.busy = map[string]bool{}
		m.retry = map[string]int64{}
	}
	if !valid(u) || m.busy[u] || len(m.busy) >= 4 || m.retry[u] > now() {
		m.Unlock()
		return cached
	}
	if len(m.retry) > 4096 {
		clear(m.retry)
	}
	m.busy[u] = true
	m.Unlock()
	fetchMark := func(ctx context.Context) []byte {
		defer func() { m.Lock(); delete(m.busy, u); m.retry[u] = now() + 600; m.Unlock() }()
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		b, _, e := fetch(c, u, 3<<20)
		if e == nil {
			if b, e = normalPNG(b); e == nil && s.putMark(u, b) == nil {
				return b
			}
		}
		return cached
	}
	if wait {
		return fetchMark(ctx)
	}
	go fetchMark(context.Background())
	return cached
}
func (s *Service) logo(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/logo/"), ".png")
	s.RLock()
	id = s.resolveID(id)
	owner := s.markOwner(id)
	exists := s.info(id).ID != ""
	choice := s.Marks[id]
	urls := slices.Clone(s.logoSources[id])
	s.RUnlock()
	if !exists {
		http.NotFound(w, r)
		return
	}
	var b []byte
	if choice == "upload" {
		b, _ = os.ReadFile(s.markPath("user:" + owner))
	}
	if choice != "" && choice != "builtin" && choice != "upload" && !slices.ContainsFunc(urls, func(u string) bool { return digest(u) == choice }) {
		choice = ""
	}
	if len(b) == 0 && choice != "builtin" {
		for _, u := range urls {
			if choice == "" || choice == digest(u) {
				b = s.remoteMark(r.Context(), u, false)
				if len(b) > 0 {
					break
				}
			}
		}
	}
	if len(b) == 0 && logos[id] {
		b, _ = files.ReadFile("assets/logos/" + id + ".png")
	}
	if len(b) == 0 {
		b = noMark
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}
func (s *Service) handleMark(w http.ResponseWriter, r *http.Request, x Request) {
	id := x.ID
	s.RLock()
	exists := s.info(id).ID != ""
	choice := s.Marks[id]
	owner := s.markOwner(id)
	urls := slices.Clone(s.logoSources[id])
	s.RUnlock()
	if !exists {
		fail(w, 404, "频道不存在")
		return
	}
	user := "user:" + id
	if x.Op == "save" {
		var b []byte
		var e error
		if x.Key == "upload" && len(x.Data) > 0 {
			b, e = normalPNG(x.Data)
			if e != nil {
				fail(w, 400, e.Error())
				return
			}
		}
		s.Lock()
		defer s.Unlock()
		ok := x.Key == "" || x.Key == "builtin" && logos[id]
		if x.Key == "upload" {
			if len(b) > 0 {
				if e = s.putMark(user, b); e != nil {
					fail(w, 500, "图片保存失败")
					return
				}
			}
			if len(b) == 0 {
				user = "user:" + owner
			}
			_, e = os.Stat(s.markPath(user))
			ok = e == nil
		}
		for _, u := range s.logoSources[id] {
			if x.Key == digest(u) {
				_, e = os.Stat(s.markPath(u))
				ok = e == nil
			}
		}
		if !ok {
			fail(w, 400, "图片已失效，请重新选择")
			return
		}
		var inherited Join
		if owner != id && (len(x.Data) > 0 || x.Key != "upload") {
			inherited = s.Book.Links[owner]
			updated := inherited
			updated.Mark = ""
			s.Book.Links[owner] = updated
		}
		s.Marks[id] = x.Key
		if s.persist() != nil {
			s.Marks[id] = choice
			if inherited.Target != "" {
				s.Book.Links[owner] = inherited
			}
			fail(w, 500, "无法保存选择")
			return
		}
		send(w, true)
		return
	}
	type option struct {
		Key, Label string
		Data       []byte
	}
	var a []option
	if b, e := os.ReadFile(s.markPath("user:" + owner)); e == nil {
		a = append(a, option{"upload", "用户上传", b})
	}
	if logos[id] {
		b, _ := files.ReadFile("assets/logos/" + id + ".png")
		a = append(a, option{"builtin", "内置", b})
	}
	for _, u := range urls {
		b := s.remoteMark(r.Context(), u, true)
		if len(b) > 0 && slices.ContainsFunc(a, func(o option) bool { return bytes.Equal(b, o.Data) }) {
			continue
		}
		a = append(a, option{digest(u), "来源 · " + host(u), b})
	}
	var last int64
	s.monitor.Lock()
	for i := len(s.monitor.events) - 1; i >= 0; i-- {
		e := s.monitor.events[i]
		if e.Channel == id && e.Kind == "台标" && e.Code == 200 {
			last = e.At
			break
		}
	}
	s.monitor.Unlock()
	send(w, map[string]any{"Options": a, "Choice": choice, "Last": last})
}
func (s *Service) guideInfo(id string) map[string]any {
	o := s.guideOwner[id]
	key := s.guideKeys[id]
	if key == "" {
		key = id
	}
	info := s.GuideMeta[o][key]
	var name string
	if src := s.input(o); src != nil {
		name = src.Name
	}
	var last int64
	s.monitor.Lock()
	for i := len(s.monitor.events) - 1; i >= 0; i-- {
		e := s.monitor.events[i]
		if e.Kind == "节目单" && e.Code == 200 {
			l := s.library(e.Library)
			if e.Library == "" {
				l = s.library(s.Default)
			}
			if l != nil && has(l, id) {
				last = e.At
				break
			}
		}
	}
	s.monitor.Unlock()
	expired := false
	for _, g := range s.guides {
		if rows := g[id]; len(rows) > 0 && rows[len(rows)-1].Stop <= now() {
			expired = true
		}
	}
	return map[string]any{"Source": name, "ID": o, "Match": info, "Last": last, "Expired": expired}
}
func (s *Service) previewStats(w http.ResponseWriter, x Request) {
	s.RLock()
	defer s.RUnlock()
	p := s.Policy
	p.Overrides = x.Policy.Overrides
	f := compile(p)
	seen := map[string]bool{}
	existing := map[string]bool{}
	type Summary struct{ Inside, Existing, New int }
	var a Summary
	for id, items := range s.Pool {
		for _, v := range items {
			existing[id+v.URL] = true
		}
	}
	for _, key := range x.IDs {
		prep, ok := s.prepared[key]
		if !ok {
			fail(w, 400, "预览过期")
			return
		}
		for _, r := range prep.Rows {
			c, _, why := f.classify(f.channel(r), r.Group)
			if why != "" || f.reject(prep.Source, r) != "" {
				continue
			}
			k := c.ID + r.URL
			if seen[k] {
				a.Inside++
			} else if existing[k] {
				a.Existing++
			} else {
				a.New++
			}
			seen[k] = true
		}
	}
	send(w, a)
}
