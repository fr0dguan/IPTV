package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

type PublicRoute struct {
	Origin                                                     string
	Key, Host, Source, Check, Slow, Protocol, Codec, Audio, IP string
	Height, Width, OK, Total                                   int
	Speed, Rate, FPS, Score                                    float64
	At, Latency                                                int64
	Pinned                                                     bool
}
type ChannelView struct {
	ShortID  string
	Previous []string `json:",omitempty"`
	Channel
	Type, Reason, Status, Now, Area string
	Logo, Guide                     bool
	LogoKey                         string
	LogoFrom                        string
	Passed                          int
	Count, Tried                    int
	At, LastGood                    int64
	Failures                        map[string]int
	Routes                          []PublicRoute
	Sources                         []string
}

func (s *Service) channelView(id string, stamp int64, stats map[string]Stat) ChannelView {
	return s.viewForLibrary(id, stamp, stats, nil)
}
func (s *Service) viewForLibrary(id string, stamp int64, stats map[string]Stat, l *Library) ChannelView {
	c := s.info(id)
	rec := s.Records[id]
	a := s.subscriptionRoutes(id, l)
	v := ChannelView{ShortID: s.publicID(id), Previous: s.oldIDs[id], Channel: c, Type: s.types[id], Reason: s.excluded[id], Status: s.state(id, a), Logo: logos[id], Sources: s.owners[id], Count: len(s.Pool[id]), At: rec.Checked, Tried: rec.Tried, LastGood: rec.LastGood, Failures: rec.Failures, Area: s.areas[id], Routes: []PublicRoute{}}
	if a := s.Points[id]; len(a) > 0 {
		v.Passed = a[len(a)-1].OK
	}
	v.LogoFrom = s.markLabel(id)
	v.LogoKey = s.markKey(id)
	v.Logo = v.LogoFrom != "占位图"
	for _, x := range a {
		k := digest(id + x.URL)
		name := x.Source
		if o := s.input(x.Source); o != nil {
			name = o.Name
		}
		v.Routes = append(v.Routes, PublicRoute{x.Source, k, host(x.URL), name, x.Check, x.Slow, x.Protocol, x.Codec, x.Audio, x.IP, x.Height, x.Width, x.OK, x.Total, x.Speed, x.Rate, x.FPS, x.Score, x.At, x.Latency, k == s.Pin[id]})
		if stats != nil {
			st := stats[x.Source]
			st.Healthy++
			stats[x.Source] = st
		}
	}
	for _, x := range s.Shows[id] {
		if x.Stop > stamp {
			v.Guide = true
			if x.Start <= stamp {
				v.Now = x.Title
			}
			break
		}
	}

	return v
}
func (s *Service) progress(w http.ResponseWriter, r *http.Request) {
	s.RLock()
	stamp := now()
	job := s.Job
	var rows []ChannelView
	ids := strings.Split(r.URL.Query().Get("ids"), ",")
	for _, id := range ids[:min(101, len(ids))] {
		if s.catalog[id].ID != "" {
			rows = append(rows, s.channelView(id, stamp, nil))
		}
	}
	s.RUnlock()
	send(w, map[string]any{"Job": job, "Channels": rows, "Stamp": stamp})
}
func (s *Service) summary(w http.ResponseWriter, r *http.Request) {
	s.RLock()
	stamp := now()
	rows := make([]ChannelView, 0, len(s.order))
	stats := clone(s.Stats)
	for k, v := range stats {
		v.Healthy = 0
		v.Tested = 0
		v.Passed = 0
		stats[k] = v
	}
	for _, id := range s.order {
		v := s.channelView(id, stamp, stats)
		for _, c := range s.Pool[id] {
			h := s.History[digest(id+c.URL)]
			if h.At < stamp-86400 {
				continue
			}
			st := stats[c.Source]
			st.Tested++
			if h.Error == "" {
				st.Passed++
			}
			stats[c.Source] = st
		}
		rows = append(rows, v)
	}
	libraries := clone(s.Libraries)
	states := map[string]map[string]string{}
	for _, l := range libraries {
		m := map[string]string{}
		for _, e := range l.Items {
			m[e.ID] = s.state(e.ID, s.subscriptionRoutes(e.ID, &l))
		}
		states[l.ID] = m
	}
	obj := map[string]any{"Channels": rows, "Libraries": libraries, "States": states, "Default": s.Default, "Job": s.Job, "Settings": clone(s.Settings), "Inputs": slices.Clone(s.Inputs), "Stats": stats, "Policy": s.Policy, "Pending": s.Pending, "PendingError": s.PendingError, "Builtins": builtins(), "Defaults": defaults(), "Groups": groups, "Types": genres, "Logs": slices.Clone(s.Logs[:min(len(s.Logs), 500)]), "LastFull": s.LastFull, "Decoder": ff != "", "IPs": addresses(), "Base": s.baseURL(r, s.Settings.LAN), "Stamp": stamp}
	s.RUnlock()
	if s.advertisedBase != "" {
		obj["FixedBase"] = true
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Vary", "Accept-Encoding")
		g, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		defer g.Close()
		json.NewEncoder(g).Encode(obj)
	} else {
		send(w, obj)
	}
}

type Request struct {
	Op, ID, Mode, Key, Name, Token, LAN string
	IDs, Targets, Times                 []string
	Library                             Library
	Policy                              Policy
	Base                                *Preferences
	Source                              Source
	Enabled                             bool
	Data                                []byte
}

func (s *Service) detail(id string) map[string]any {
	type Line struct {
		Key, Host, Source, Error string
		Disabled                 bool
		At                       int64
	}
	var lines []Line
	for _, c := range s.Pool[id] {
		k := digest(id + c.URL)
		h := s.History[k]
		src := c.Source
		if o := s.input(src); o != nil {
			src = o.Name
		}
		lines = append(lines, Line{k, host(c.URL), src, h.Error, s.Disabled[k], h.At})
	}
	return map[string]any{"Shows": s.Shows[id], "Lines": lines, "Points": s.Points[id]}
}
func (s *Service) manage(w http.ResponseWriter, r *http.Request, op string) {
	var x Request
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		fail(w, 400, "输入错误或文件过大")
		return
	}
	if op == "duplicates" {
		s.RLock()
		defer s.RUnlock()
		send(w, s.duplicates())
		return
	}
	if op == "marks" {
		s.handleMark(w, r, x)
		return
	}
	if op == "batchStats" {
		s.previewStats(w, x)
		return
	}
	if op == "run" {
		s.RLock()
		ok := tasks[x.Mode] != "" && x.Mode != "quick" && x.Mode != "import"
		if x.Mode == "mine" {
			ok = true
			for _, id := range x.IDs {
				if s.library(id) == nil {
					ok = false
				}
			}
			x.ID = strings.Join(x.IDs, ",")
		} else if x.Mode == "one" {
			ok = s.info(x.ID).ID != ""
		} else if x.Mode == "library" {
			ok = s.library(x.ID) != nil
		} else if x.Mode == "batch" {
			ok = len(x.IDs) > 0
			for _, id := range x.IDs {
				if o := s.input(id); o == nil || o.Off {
					ok = false
				}
			}
			x.ID = strings.Join(x.IDs, ",")
		}
		s.RUnlock()
		if !ok {
			fail(w, 400, "检测范围无效")
			return
		}
		if !s.submit(x.Mode, x.ID, x.Enabled) {
			fail(w, 409, "等待队列已满或范围无效")
			return
		}
		send(w, true)
		return
	}
	if op == "preview" {
		s.preview(w, r, x)
		return
	}
	if op == "detail" || op == "inspect" || op == "download" {
		s.RLock()
		if op == "detail" {
			x.ID = s.resolveID(x.ID)
		}
		defer s.RUnlock()
		if op == "download" {
			l := Library{Include: true}
			for _, k := range x.IDs {
				k = s.resolveID(k)
				if s.info(k).ID != "" {
					l.Items = append(l.Items, Entry{ID: k})
				}
			}
			if x.Mode != "txt" {
				x.Mode = "m3u"
			}
			s.output(w, r, l, x.Mode)
			return
		}
		if op == "detail" {
			info := s.detail(x.ID)
			var library *Library
			if x.Key != "" {
				library = s.library(x.Key)
				if library == nil || !has(library, x.ID) {
					fail(w, 404, "频道已移出此库")
					return
				}
			}
			info["GuideInfo"] = s.guideInfo(x.ID)
			info["Channel"] = s.viewForLibrary(x.ID, now(), nil, library)
			info["Retained"] = len(s.routes(x.ID, nil))
			send(w, info)
			return
		}
		if x.Token != "" {
			p, ok := s.prepared[x.Token]
			if !ok || now()-p.At > 900 {
				fail(w, 400, "预览过期，请重新导入")
				return
			}
			policy := s.Policy
			policy.Overrides = x.Policy.Overrides
			if err := validate(policy, s.Settings.Times); err != nil {
				fail(w, 400, err.Error())
				return
			}
			st, rows := s.scan(p.Source, p.Rows, compile(policy), false, map[string]bool{})
			send(w, map[string]any{"Stats": st, "Rows": rows, "Token": x.Token, "Name": p.Source.Name})
			return
		}
		o := s.input(x.ID)
		if o == nil {
			fail(w, 404, "来源不存在")
			return
		}
		st, rows := s.inspect(*o, s.raw[o.ID], s.guides[o.ID])
		send(w, map[string]any{"Stats": st, "Rows": rows})
		return
	}
	if op != "manage" {
		fail(w, 404, "未知操作")
		return
	}
	s.Lock()
	result, run, e := s.change(x)
	s.Unlock()
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	if run != "" {
		mode, id, _ := strings.Cut(run, ":")
		if !s.submit(mode, id, false) {
			result += " · 已有任务，请稍后检测"
		}
	}
	send(w, result)
}
func (s *Service) inspect(o Source, a []Raw, g map[string][]Show) (Stat, []Detail) {
	if !o.Guide {
		return s.scan(o, a, compile(s.Policy), false, map[string]bool{})
	}
	st := Stat{Count: len(g), Unique: len(g)}
	var rows []Detail
	for id, ls := range g {
		c := s.info(id)
		st.Programs += len(ls)
		rows = append(rows, Detail{ID: id, Name: c.Name, Group: c.Group, Reason: fmt.Sprintf("%d 个节目", len(ls))})
	}
	return st, rows
}
func (s *Service) preview(w http.ResponseWriter, r *http.Request, x Request) {
	o := x.Source
	o.Name = strings.TrimSpace(o.Name)
	o.URL = strings.TrimSpace(o.URL)
	if o.Name == "" || !clean(o.Name) || !clean(o.Note) || len(o.Mapping) > 64000 {
		fail(w, 400, "请检查名称、备注与映射")
		return
	}
	s.RLock()
	old := s.input(o.ID)
	if o.ID != "" && old == nil {
		s.RUnlock()
		fail(w, 404, "来源不存在")
		return
	}
	o.Builtin = false
	if old != nil {
		o.Builtin = old.Builtin
		o.Guide = old.Guide
	} else {
		o.ID = random()[:20]
	}
	if o.Builtin {
		o.File = false
	}
	s.RUnlock()
	if o.Trust != "" && (!o.File || o.Guide || !endpoint(o.Trust)) {
		fail(w, 400, "仅上传或粘贴的频道可授权指定私网 IP:端口")
		return
	}
	if o.File {
		o.URL = ""
	}
	ctx, stop := context.WithTimeout(r.Context(), 42*time.Second)
	defer stop()
	p, e := s.prepare(ctx, o, x.Data)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	s.Lock()
	defer s.Unlock()
	for k, v := range s.prepared {
		if now()-v.At > 900 {
			delete(s.prepared, k)
		}
	}
	if len(s.prepared) >= 8 {
		var oldest string
		for k, v := range s.prepared {
			if oldest == "" || s.prepared[oldest].At > v.At {
				oldest = k
			}
		}
		delete(s.prepared, oldest)
	}
	key := random()
	s.prepared[key] = p
	st, rows := s.inspect(o, p.Rows, p.Guide)
	if o.Guide {
		for i, v := range rows {
			if m := p.Meta[v.ID]; m.XML != "" {
				rows[i].Reason += " · " + m.XML + " · " + m.Basis
				if m.Conflict {
					rows[i].Reason += " · 同名冲突"
				}
			}
		}
	}
	send(w, map[string]any{"Token": key, "Stats": st, "Rows": rows, "Name": o.Name})
}
func (s *Service) change(x Request) (msg, run string, err error) {
	msg = "已保存"
	reject := func(v string) (string, string, error) { return "", "", fmt.Errorf("%s", v) }
	if s.Job.Running && slices.Contains([]string{"commit", "inputs", "restore", "deleteSource", "line", "sourceMeta"}, x.Op) {
		return reject("请先停止当前任务，再修改检测或来源配置")
	}
	before := clone(s.DB)
	defer func() {
		if err == nil {
			s.syncDefault()
			err = s.persist()
			if err == nil && (x.Op == "delete" || x.Op == "edit" && libraryOutput(x.Library.Output).Transport == "direct") {
				s.monitor.stopLibrary(x.ID)
			}
		}
		if err != nil {
			reindex := !s.Job.Running && (!reflect.DeepEqual(before.Policy, s.Policy) || !reflect.DeepEqual(before.Book, s.Book))
			s.DB = before
			s.indexIDs()
			if reindex {
				s.rebuild()
				if len(s.guides) > 0 {
					s.combine()
				}
			}
		}
	}()
	switch x.Op {
	case "identity":
		if s.Job.Running || s.Pending != nil {
			return reject("请等待当前任务和设置变更完成")
		}
		if e := s.editIdentity(x); e != nil {
			return reject(e.Error())
		}
		s.rebuild()
		if len(s.guides) > 0 {
			s.combine()
		}
	case "add", "create", "edit", "delete", "clone", "up", "down":
		l := s.library(x.ID)
		if x.Op != "create" && x.Op != "add" && l == nil {
			return reject("频道库已不存在")
		}
		if x.Op == "clone" {
			x.Library = clone(*l)
			x.Library.Name = x.Name
		}
		if x.Op == "add" {
			x.Library.Name = x.Name
		}
		x.Library.Name = strings.TrimSpace(x.Library.Name)
		if x.Op == "edit" || x.Op == "create" || x.Op == "clone" || x.Op == "add" && x.Library.Name != "" {
			v := x.Library
			if v.Name == "" || !clean(v.Name) || !clean(v.Note) || v.Min < 0 || v.FPS < 0 {
				return reject("请检查频道库名称与设置")
			}
			for _, b := range s.Libraries {
				if b.Name == v.Name && (x.Op != "edit" || b.ID != x.ID) {
					return reject("频道库名称已存在")
				}
			}
			seen := map[string]bool{}
			for i, a := range v.Items {
				a.ID = s.resolveID(a.ID)
				v.Items[i].ID = a.ID
				if s.info(a.ID).ID == "" || seen[a.ID] || !clean(a.Name+a.Number+a.Group) {
					return reject("频道不存在、重复或名称过长")
				}
				seen[a.ID] = true
				s.Known[a.ID] = s.info(a.ID)
			}
			if len(v.Cover) > 80 || !clean(v.Cover) {
				return reject("封面无效")
			}
			o := libraryOutput(v.Output)
			if v.Output != nil && *v.Output != o {
				return reject("视频传输方式无效")
			}
			v.Output = &o
			v.Include = true
			if x.Op == "edit" || x.Op == "create" {
				msg = "已保存，客户端下次刷新订阅后生效"
			}
			v.Updated = now()
			if x.Op == "edit" {
				v.Updated = max(v.Updated, l.Updated+1)
			}
			if x.Op == "edit" {
				if v.ID != x.ID {
					return reject("频道库无效")
				}
				if x.Library.Updated != l.Updated {
					return reject("频道库已经变化，请刷新再试")
				}
				v.Created130 = l.Created130
				*l = v
			} else {
				v.ID = random()[:20]
				v.Created130 = true
				if x.Op == "add" {
					v.Items = nil
				}
				s.Libraries = append(s.Libraries, v)
				if x.Op == "add" {
					x.Targets = append(x.Targets, v.ID)
				}
			}
		}
		if x.Op == "add" {
			if len(x.Targets) == 0 || len(x.IDs) == 0 {
				return reject("请勾选频道和目标频道库")
			}
			added, dup := 0, 0
			for _, k := range x.Targets {
				l = s.library(k)
				if l == nil {
					return reject("目标频道库不存在")
				}
				seen := map[string]bool{}
				for _, a := range l.Items {
					seen[a.ID] = true
				}
				for _, id := range x.IDs {
					id = s.resolveID(id)
					c := s.info(id)
					if c.ID == "" {
						return reject("频道已变更，请刷新")
					}
					if seen[id] {
						dup++
						continue
					}
					added++
					seen[id] = true
					s.Known[id] = c
					l.Items = append(l.Items, Entry{ID: id})
				}
				l.Updated = max(now(), l.Updated+1)
			}
			msg = fmt.Sprintf("已保存到 %d 个频道库，新增 %d 项，跳过 %d 项重复", len(x.Targets), added, dup)
		} else if x.Op == "delete" || x.Op == "up" || x.Op == "down" {
			i := slices.IndexFunc(s.Libraries, func(a Library) bool { return a.ID == x.ID })
			if x.Op == "delete" {
				s.Libraries = slices.Delete(s.Libraries, i, i+1)
			} else {
				j := i + 1
				if x.Op == "up" {
					j = i - 1
				}
				if j >= 0 && j < len(s.Libraries) {
					s.Libraries[i], s.Libraries[j] = s.Libraries[j], s.Libraries[i]
				}
			}
		}
	case "policy":
		return s.savePreferences(x)
	case "discard":
		if x.Base == nil || !reflect.DeepEqual(s.editable(), *x.Base) {
			return reject("设置已经变化，请刷新后核对")
		}
		s.Pending = nil
		s.PendingError = ""
		msg = "已撤回待应用项，更新计划保持不变"
	case "focus":
		if s.info(x.ID).ID == "" {
			return reject("频道不存在")
		}
		p := s.editable()
		if x.Enabled != slices.ContainsFunc(p.Focus, func(v Watch) bool { return v.ID == x.ID }) {
			p.Focus = slices.DeleteFunc(slices.Clone(p.Focus), func(v Watch) bool { return v.ID == x.ID })
			if x.Enabled {
				p.Focus = append(p.Focus, Watch{x.ID, normalPeriod(p.Policy), retryPeriod(p.Policy), p.Keep, 0, true, true})
			}
			if p.Schedule != nil {
				tmp := *p.Schedule
				tmp.Inherit = slices.DeleteFunc(slices.Clone(tmp.Inherit), func(k string) bool { return k == x.ID })
				if x.Enabled {
					tmp.Inherit = append(tmp.Inherit, x.ID)
				}
				p.Schedule = &tmp
			}
			if len(p.Focus) == 0 {
				p.Focus = nil
			}
			return s.savePreferences(Request{Policy: p.Policy, Times: p.Times, LAN: p.LAN})
		}
	case "line":
		if !slices.ContainsFunc(s.Pool[x.ID], func(c Candidate) bool { return digest(x.ID+c.URL) == x.Key }) {
			return reject("线路已经变化")
		}
		if x.Mode == "pin" {
			if x.Enabled {
				s.Pin[x.ID] = x.Key
			} else {
				delete(s.Pin, x.ID)
			}
		} else {
			if x.Enabled {
				delete(s.Disabled, x.Key)
				run = "one:" + x.ID
			} else {
				s.Disabled[x.Key] = true
				if s.Pin[x.ID] == x.Key {
					delete(s.Pin, x.ID)
				}
			}
		}
		rec := s.Records[x.ID]
		rec.Routes = s.ranked(x.ID, rec.Routes)
		s.Records[x.ID] = rec
	case "commit":
		if x.Base != nil {
			if s.Policy.Overrides != x.Base.Overrides || s.Pending != nil {
				return reject("分类设置已变化，请重新预览")
			}
			s.Policy.Overrides = x.Policy.Overrides
			if e := validate(s.Policy, s.Settings.Times); e != nil {
				return reject(e.Error())
			}
		}
		if len(x.IDs) == 0 {
			return reject("请先预览来源")
		}
		var live []string
		for _, key := range x.IDs {
			p, ok := s.prepared[key]
			if !ok || now()-p.At > 900 {
				return reject("预览已过期，请重新预览")
			}
		}
		for _, key := range x.IDs {
			p := s.prepared[key]
			o := p.Source
			if e := s.apply(p); e != nil {
				return reject("无法保存来源，请检查磁盘")
			}
			if src := s.input(o.ID); src != nil {
				*src = o
			} else {
				s.Inputs = append(s.Inputs, o)
			}
			if !o.Guide && !o.Off {
				live = append(live, o.ID)
			}
			s.log(Log{Kind: "来源", Target: o.ID, Name: o.Name, Message: "导入成功", Done: s.Stats[o.ID].Count})
			delete(s.prepared, key)
		}
		s.rebuild()
		if len(s.guides) > 0 {
			s.combine()
		}
		if len(live) > 0 {
			run = "import:" + strings.Join(live, ",")
		}
	case "inputs", "restore", "deleteSource", "sourceMeta":
		if len(x.IDs) == 0 {
			return reject("请选择来源")
		}
		guideChanged := false
		for _, id := range x.IDs {
			if s.input(id) == nil || x.Op == "deleteSource" && s.input(id).Builtin {
				return reject("内置来源只支持停用或恢复")
			}
		}
		for _, id := range x.IDs {
			o := s.input(id)
			if o == nil {
				continue
			}
			guideChanged = guideChanged || o.Guide
			switch x.Op {
			case "inputs":
				o.Off = !x.Enabled
			case "sourceMeta":
				if !clean(x.Source.Name+x.Source.Note) || strings.TrimSpace(x.Source.Name) == "" {
					return reject("请填写来源名称")
				}
				o.Name = x.Source.Name
				o.Note = x.Source.Note
				o.Priority = x.Source.Priority
			case "restore":
				for _, v := range builtins() {
					if v.ID == id {
						v.Off = o.Off
						if o.URL != v.URL {
							s.drop(*o)
							if !v.Off {
								run = "batch:" + id
							}
						}
						*o = v
					}
				}
			case "deleteSource":
				s.drop(*o)
				s.Inputs = slices.DeleteFunc(s.Inputs, func(a Source) bool { return a.ID == id })
			}
		}
		s.rebuild()
		if guideChanged {
			s.combine()
		}
	default:
		return reject("未知操作")
	}
	return
}
func (s *Service) drop(o Source) {
	delete(s.Stats, o.ID)
	delete(s.raw, o.ID)
	delete(s.guides, o.ID)
	delete(s.GuideMeta, o.ID)
	os.Remove(s.cache(o))
	os.Remove(filepath.Join(s.data, "upload-"+o.ID))
}
