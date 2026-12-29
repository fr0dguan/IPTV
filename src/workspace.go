package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Entry struct{ ID, Name, Group, Number string }
type Output struct {
	Transport string
}

// Libraries saved before transport selection always proxied their streams.
func libraryOutput(old *Output) Output {
	if old != nil && old.Transport == "direct" {
		return Output{"direct"}
	}
	return Output{"nas"}
}

type Library struct {
	Created130                bool
	Cover                     string
	Output                    *Output
	ID, Name, Note            string
	Items                     []Entry
	Updated                   int64
	Override, Strict, Include bool
	Min, FPS                  int
	Codec                     string
}
type Source struct {
	ID, Name, URL, Note, Priority, Mapping, Trust string
	Guide, Builtin, Off, File                     bool
}
type Stat struct {
	At, Good                                                                          int64
	State                                                                             string
	Count, Unique, Accepted, Duplicate, New, Added, Healthy, Programs, Tested, Passed int
	Reasons                                                                           map[string]int
}
type Log struct {
	Origin                      string
	Channel, Task, Target, Mode string
	At                          int64
	Kind, Name, Message         string
	Done, Pass                  int
	Bytes                       int64
}
type Watch struct {
	ID                      string
	Every, Retry, Keep, Min int
	Loose, Diverse          bool
}
type Policy struct {
	Schedule   *Plans
	Protection Protection

	Auto, Startup, GuideAuto, Strict, Diverse, Unknown, NoInterlace, Freeze, Black, Silent, Repeat                             bool
	GuideTime, Profile, Operator, IP, Preferred, White, Block, Deny, Aliases, Overrides, Local                                 string
	Groups, Types, Protocols, Origins, Codecs, Networks                                                                        []string
	Workers, Connect, Timeout, Retries, Retention, Days, Keep, PerHost, Limit, Min, Max, Target, FPS, Latency, Success, Window int
	Rate, Speed                                                                                                                float64
	Focus                                                                                                                      []Watch
}

var groups = []string{"央视", "卫视", "香港", "澳门", "台湾", "地方台", "数字付费", "轮播", "网络", "广播", "购物", "成人", "未分类"}
var genres = []string{"综合", "新闻", "财经", "体育", "电影", "电视剧", "综艺", "纪录片", "少儿", "科教", "音乐", "戏曲", "军事", "农业", "文化", "生活", "教育", "其他"}

func defaults() Policy {
	return Policy{Auto: true, Startup: true, GuideAuto: true, GuideTime: "05:30", Profile: "均衡", Groups: groups[:5], Types: genres, Protocols: []string{"HLS", "HTTP-TS"}, Origins: []string{"内置", "自定义"}, Networks: []string{"公网"}, Codecs: []string{"H264", "H265", "AV1", "其他"}, Preferred: "H264", IP: "全部", Operator: "移动", Workers: 6, Connect: 8, Timeout: 30, Retries: 1, Retention: 7, Days: 30, Keep: 5, PerHost: 2, Target: 1080, Latency: 5000, Window: 7, Rate: 1, Diverse: true, Unknown: true, Freeze: true, Repeat: true, Black: true, Focus: []Watch{{"jade", 30, 10, 5, 0, true, true}}}
}

type Point struct {
	At        int64
	OK, Total int
	Speed     float64
	Bytes     int64
	Change    string
}
type Workspace struct {
	Book      *IdentityBook
	Marks     map[string]string
	PlanSlots map[string]int64
	Queue     []RequestJob
	GuideMeta map[string]map[string]MatchInfo

	Schema       int
	Pending      *Policy `json:",omitempty"`
	PendingError string  `json:",omitempty"`
	Libraries    []Library
	Default      string
	Inputs       []Source
	Stats        map[string]Stat
	Policy       Policy
	Known        map[string]Channel
	Pin          map[string]string
	Disabled     map[string]bool
	Logs         []Log
	Points       map[string][]Point
	GuideSlot    string
}

func clean(v string) bool { return !strings.ContainsAny(v, "\r\n\x00") && len(v) <= 320 }
func (s *Service) library(id string) *Library {
	for i := range s.Libraries {
		if s.Libraries[i].ID == id {
			return &s.Libraries[i]
		}
	}
	return nil
}
func (s *Service) input(id string) *Source {
	for i := range s.Inputs {
		if s.Inputs[i].ID == id {
			return &s.Inputs[i]
		}
	}
	return nil
}
func builtins() []Source {
	a := []Source{{ID: "seed", Name: "内置备用清单", Builtin: true, Priority: "备用"}}
	for i, f := range cfg.Feeds {
		a = append(a, Source{ID: fmt.Sprint("f", i), Builtin: true, Name: f.Name, URL: f.URL, Priority: "普通"})
	}
	names := []string{"CCSH · 综合", "EPG.pw · 内地", "EPG.pw · 香港", "EPG.pw · 台湾"}
	for i, u := range cfg.EPG {
		a = append(a, Source{ID: fmt.Sprint("g", i), Builtin: true, Name: names[i], URL: u, Guide: true, Priority: "普通"})
	}
	return a
}

func (s *Service) logCutoff(t int64) int64 { return t - int64(s.Policy.Days)*86400 }

func (s *Service) pruneLogs(t int64) bool {
	cutoff := s.logCutoff(t)
	before := len(s.Logs)
	s.Logs = slices.DeleteFunc(s.Logs, func(e Log) bool { return e.At < cutoff })
	return len(s.Logs) != before
}

func (s *Service) log(x Log) {
	x.At = now()
	if x.Kind == "来源" {
		x.Origin = x.Target
	}
	if s.Job.Running {
		x.Task = s.Job.Key
	}
	s.Logs = append([]Log{x}, s.Logs...)
	if len(s.Logs) > 3000 {
		s.Logs = s.Logs[:3000]
	}
	s.pruneLogs(x.At)
}
func (s *Service) persist() error { return atomic(filepath.Join(s.data, "state.json"), s.DB) }
func (s *Service) migrate(existing bool) {
	if s.Schema > 2 || s.Schema == 2 && s.Book == nil {
		panic("配置来自更高版本，已停止写入")
	}
	if s.Schema != 0 {
		s.initIDs(existing)
	}
	if s.Schema == 0 {
		if existing {
			backup := filepath.Join(s.data, "backup-1.0-"+time.Now().Format("20060102-150405.000"))
			if err := os.Mkdir(backup, 0700); err != nil {
				panic(err)
			}
			fs, e := os.ReadDir(s.data)
			if e != nil {
				panic(e)
			}
			for _, f := range fs {
				if !f.Type().IsRegular() || !slices.Contains([]string{".json", ".feed"}, filepath.Ext(f.Name())) {
					continue
				}
				b, e := os.ReadFile(filepath.Join(s.data, f.Name()))
				if e != nil {
					panic(e)
				}
				if e = os.WriteFile(filepath.Join(backup, f.Name()), b, 0600); e != nil {
					panic(e)
				}
			}
		}
		s.Workspace = Workspace{Schema: 1, Policy: defaults(), Default: random()[:20], Inputs: builtins(), Stats: map[string]Stat{}, Known: map[string]Channel{}, Pin: map[string]string{}, Disabled: map[string]bool{}, Points: map[string][]Point{}}
		l := Library{Created130: !existing, ID: s.Default, Name: "默认频道库", Updated: now(), Include: true}
		for _, id := range s.Settings.Selected {
			if byID[id].ID != "" {
				l.Items = append(l.Items, Entry{ID: id})
			}
		}
		s.Libraries = []Library{l}
		for i, u := range s.Settings.Extra {
			s.Inputs = append(s.Inputs, Source{ID: random()[:20], Name: fmt.Sprintf("补充 %d", i+1), URL: u, Priority: "普通"})
		}
		if s.Settings.Guide != "" {
			s.Inputs = append(s.Inputs, Source{ID: random()[:20], Name: "自定义节目单", URL: s.Settings.Guide, Guide: true, Priority: "优先"})
		}
		s.Settings.Extra = nil
		s.Settings.Guide = ""
		for _, f := range s.Inputs {
			if f.Guide || f.ID == "seed" {
				continue
			}
			var a []Candidate
			if !load(filepath.Join(s.data, digest(f.URL)+".feed"), &a) {
				for _, ls := range s.Pool {
					for _, v := range ls {
						if v.Source == f.Name {
							a = append(a, v)
						}
					}
				}
			}
			if len(a) > 0 {
				if e := atomic(s.cache(f), convert(a)); e != nil {
					panic(e)
				}
			}
		}
		if existing {
			s.log(Log{Kind: "升级", Name: "1.2.0", Message: "已备份配置并迁移原勾选"})
		}
	}
	// Old modes are ignored. Only an explicit direct transport may expose URLs.
	for i := range s.Libraries {
		o := libraryOutput(s.Libraries[i].Output)
		s.Libraries[i].Output = &o
	}
	if s.Marks == nil {
		s.Marks = map[string]string{}
	}
	if s.PlanSlots == nil {
		s.PlanSlots = map[string]int64{}
	}
	if s.GuideMeta == nil {
		s.GuideMeta = map[string]map[string]MatchInfo{}
	}
	if s.Book == nil {
		s.initIDs(false)
	}
	s.raw = map[string][]Raw{"seed": convert(seeds())}
	s.guides = map[string]map[string][]Show{}
	s.testing = map[string]bool{}
	for _, f := range s.Inputs {
		if f.ID == "seed" {
			continue
		}
		if f.Guide {
			var g map[string][]Show
			if load(s.cache(f), &g) {
				s.guides[f.ID] = g
			}
			continue
		}
		var a []Raw
		if load(s.cache(f), &a) {
			s.raw[f.ID] = a
		}
	}
	for i, o := range s.Inputs {
		if o.ID == "seed" && o.Name == "离线种子" {
			s.Inputs[i].Name = "内置备用清单"
		}
	}
	s.rebuild()
	s.finishPreferences()
	if len(s.guides) > 0 {
		s.combine()
	}
	s.indexIDs()
	s.Schema = 2
	s.pruneLogs(now())
	if e := s.persist(); e != nil {
		panic(e)
	}
}
func (s *Service) cache(f Source) string { return filepath.Join(s.data, "source-"+f.ID+".json") }
func (s *Service) info(id string) Channel {
	if c, ok := s.catalog[id]; ok {
		return c
	}
	return s.Known[id]
}
func list(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
}
func rules(text string) ([]*regexp.Regexp, error) {
	var a []*regexp.Regexp
	for _, l := range list(text) {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		switch {
		case strings.HasPrefix(l, "~"):
			l = l[1:]
		case strings.HasPrefix(l, "="):
			l = "^" + regexp.QuoteMeta(l[1:]) + "$"
		default:
			l = regexp.QuoteMeta(l)
		}
		re, e := regexp.Compile("(?i)" + l)
		if e != nil {
			return nil, fmt.Errorf("正则无效 %s", l)
		}
		a = append(a, re)
	}
	return a, nil
}
func matches(a []*regexp.Regexp, v string) bool {
	for _, r := range a {
		if r.MatchString(v) {
			return true
		}
	}
	return false
}
func pairs(v string) map[string]string {
	m := map[string]string{}
	for _, l := range list(v) {
		k, w, ok := strings.Cut(l, "=")
		if ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(w)
		}
	}
	return m
}
func validate(p Policy, times []string) error {
	if len(times) == 0 || len(times) > 12 {
		return fmt.Errorf("请填写 1–12 个更新时间")
	}
	for _, v := range append(slices.Clone(times), p.GuideTime) {
		if _, e := time.Parse("15:04", v); e != nil || len(v) != 5 {
			return fmt.Errorf("时间请使用 HH:mm")
		}
	}
	for _, v := range [][3]int{{p.Workers, 1, 20}, {p.Connect, 1, 60}, {p.Timeout, p.Connect, 180}, {p.Retries, 0, 3}, {p.Days, 1, 180}, {p.Retention, 1, 90}, {p.Keep, 1, 10}, {p.PerHost, 0, 10}, {p.Limit, 0, 1000}, {p.Success, 0, 100}, {p.Window, 1, 30}, {p.Min, 0, 8640}, {p.Max, 0, 8640}, {p.FPS, 0, 240}, {p.Latency, 0, 120000}} {
		if v[0] < v[1] || v[0] > v[2] {
			return fmt.Errorf("数值超出范围 %d–%d", v[1], v[2])
		}
	}
	if p.Max > 0 && p.Min > p.Max || p.Rate < 0 || p.Speed < 0 {
		return fmt.Errorf("质量范围无效")
	}
	for _, v := range []string{p.Block, p.White, p.Deny, p.Local} {
		if len(v) > 16384 {
			return fmt.Errorf("规则过长")
		}
		if _, e := rules(v); e != nil {
			return e
		}
	}
	for _, v := range list(p.White) {
		if slices.Contains(list(p.Block), v) {
			return fmt.Errorf("黑白名单冲突 %s", v)
		}
	}
	for _, v := range []string{p.Aliases, p.Overrides} {
		for _, l := range list(v) {
			a, b, ok := strings.Cut(l, "=")
			if !ok || !clean(a+b) || a == "" || b == "" {
				return fmt.Errorf("请按 名称=目标 逐行填写")
			}
		}
	}
	for _, v := range pairs(p.Overrides) {
		a, b, _ := strings.Cut(v, "/")
		if !slices.Contains(groups, a) || b != "" && !slices.Contains(genres, b) {
			return fmt.Errorf("分组或类型不存在 %s", v)
		}
	}
	seen := map[string]bool{}
	for _, w := range p.Focus {
		if w.ID == "" || seen[w.ID] || w.Every < 1 || w.Retry < 1 || w.Every > 10080 || w.Retry > 10080 || w.Keep < 1 || w.Keep > 10 || w.Min < 0 {
			return fmt.Errorf("请检查重点频道、间隔与保留数量")
		}
		seen[w.ID] = true
	}
	return nil
}
func endpoint(v string) bool {
	h, p, e := net.SplitHostPort(v)
	n, err := strconv.Atoi(p)
	ip := net.ParseIP(h)
	return e == nil && err == nil && n > 0 && n <= 65535 && ip != nil && ip.IsPrivate() && h != dockerHostIP && !slices.Contains(addresses(), h)
}
func trusted(v, target string) bool {
	if target == "" || !endpoint(target) || len(v) > 3000 || strings.ContainsAny(v, "\r\n\t |\\\"") {
		return false
	}
	u, e := url.Parse(v)
	return e == nil && u.User == nil && u.Host == target && (u.Scheme == "http" || u.Scheme == "https")
}
func clone[T any](v T) T { var x T; b, _ := json.Marshal(v); json.Unmarshal(b, &x); return x }
