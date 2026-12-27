package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Raw struct{ Name, Group, URL, Hint, Logo string }
type Detail struct{ ID, Name, Group, Host, Reason, Original, OriginalGroup, Type, Basis string }
type Prepared struct {
	Source Source
	Rows   []Raw
	Meta   map[string]MatchInfo
	Guide  map[string][]Show
	Data   []byte
	At     int64
}

var logoAttr = regexp.MustCompile(`(?i)tvg-logo="([^"]+)"`)
var groupAttr = regexp.MustCompile(`(?i)group-title="([^"]+)"`)

func convert(a []Candidate) []Raw {
	var out []Raw
	for _, c := range a {
		if ch := byID[c.ID]; ch.ID != "" {
			out = append(out, Raw{ch.Name, ch.Group, c.URL, "", ""})
		}
	}
	return out
}
func parseRaw(data []byte) []Raw {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 4096), 1<<20)
	var a []Raw
	var name, g, group, hint, logo string
	for sc.Scan() {
		l := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "#EXTINF") {
			logo = ""
			if m := logoAttr.FindStringSubmatch(l); len(m) > 1 && valid(m[1]) {
				logo = m[1]
			}
			name = strings.TrimSpace(l[strings.LastIndex(l, ",")+1:])
			g = ""
			hint = ""
			if m := groupAttr.FindStringSubmatch(l); len(m) > 1 {
				g = m[1]
			}
			for _, m := range attr.FindAllStringSubmatch(l, -1) {
				v := strings.Split(m[1], "@")[0]
				if match(v) != "" {
					hint = v
					break
				}
			}
			continue
		}
		if strings.HasPrefix(l, "#") {
			continue
		}
		if !strings.Contains(strings.SplitN(l, ",", 2)[0], "://") {
			k, v, ok := strings.Cut(l, ",")
			if !ok {
				continue
			}
			if strings.TrimSpace(v) == "#genre#" {
				group = strings.TrimSpace(k)
				continue
			}
			name = strings.TrimSpace(k)
			g = group
			hint = ""
			l = v
		}
		if name == "" || !clean(name) || len(g) > 512 {
			continue
		}
		for _, u := range strings.Split(l, "#") {
			u = strings.TrimSpace(strings.Split(u, "$")[0])
			if u == "" || len(u) > 3000 {
				continue
			}
			a = append(a, Raw{name, g, u, hint, logo})
			if len(a) >= 30000 {
				return a
			}
		}
		name = ""
		logo = ""
		hint = ""
		g = ""
	}
	return a
}

var provinces = regexp.MustCompile(`北京|天津|上海|重庆|河北|河南|云南|辽宁|黑龙江|湖南|安徽|山东|新疆|江苏|浙江|江西|湖北|广西|甘肃|山西|内蒙古|陕西|吉林|福建|贵州|广东|青海|西藏|四川|宁夏|海南|阳江|广州|深圳|东莞|湛江|中山|珠海|惠州|肇庆|潮州|汕头|汕尾|揭阳|茂名|佛山|韶关|清远|江门|河源|梅州|云浮|地方|县级|市级|地市`)
var gd = regexp.MustCompile(`阳江|广州|深圳|东莞|湛江|中山|珠海|惠州|肇庆|潮州|汕头|汕尾|揭阳|茂名|佛山|韶关|清远|江门|河源|梅州|云浮`)
var extraGroups = [][2]string{{"成人", "成人|18\\+|情色"}, {"购物", "购物|购|商城"}, {"广播", "广播|电台|收音|radio|^fm"}, {"轮播", "轮播|循环"}, {"网络", "网络|直播间|网红"}, {"数字付费", "付费|数字|收费"}, {"央视", "央视|^cctv"}, {"卫视", "卫视"}, {"香港", "香港|^tvb|港綜"}, {"澳门", "澳门"}, {"台湾", "台湾"}}
var compiledGroups = []*regexp.Regexp{}

func init() {
	for _, x := range extraGroups {
		compiledGroups = append(compiledGroups, regexp.MustCompile("(?i)"+x[1]))
	}
}

var genreWords = [][2]string{{"体育", "体育 足球 篮球 奥运 高尔夫 体育赛事 cctv5 cctv16"}, {"财经", "财经 经济 金融 cctv2"}, {"新闻", "新闻 资讯 时事 cctv13"}, {"电影", "电影 影院 cctv6"}, {"电视剧", "剧 影视 cctv8"}, {"综艺", "综艺 娱乐 cctv3"}, {"纪录片", "纪录 纪实 cctv9"}, {"少儿", "卡通 动漫 少儿 儿童 cctv14"}, {"科教", "科教 科学 cctv10"}, {"音乐", "音乐 cctv15"}, {"戏曲", "戏曲 戏剧 cctv11"}, {"军事", "军事 国防 cctv7"}, {"农业", "农业 农村 cctv17"}, {"文化", "文化"}, {"教育", "教育"}, {"生活", "生活 法制 法治 cctv12"}, {"综合", "综合 卫视 翡翠台 cctv1"}}

func genre(c Channel) string {
	v := normal(c.Name)
	for _, g := range genreWords {
		for _, w := range strings.Fields(g[1]) {
			if strings.Contains(v, w) {
				return g[0]
			}
		}
	}
	return "其他"
}

type filter struct {
	p                         Policy
	block, white, deny, local []*regexp.Regexp
	alias, fix                map[string]string
}

func compile(p Policy) filter {
	f := filter{p: p, alias: pairs(p.Aliases), fix: pairs(p.Overrides)}
	f.block, _ = rules(p.Block)
	f.white, _ = rules(p.White)
	f.deny, _ = rules(p.Deny)
	f.local, _ = rules(p.Local)
	return f
}
func (f filter) channel(x Raw) Channel {
	name, over := f.alias[x.Name]
	if !over {
		name = x.Name
	}
	id := match(name)
	if id == "" && !over {
		id = match(x.Hint)
	}
	if c := byID[id]; c.ID != "" {
		return c
	}
	g := "未分类"
	word := trad.Replace(name + " " + x.Group)
	for i, re := range compiledGroups {
		if re.MatchString(word) {
			g = extraGroups[i][0]
			break
		}
	}
	if g == "未分类" && provinces.MatchString(word) {
		g = "地方台"
	}
	key := normal(name)
	if key == "" {
		key = name
	}
	if over && strings.HasPrefix(name, "!") {
		name = name[1:]
		key = "split:" + name
	}
	return Channel{ID: "d" + digest(key), Name: name, Group: g}
}
func (f filter) classify(c Channel, g string) (Channel, string, string) {
	t := genre(c)
	if k := f.fix[c.Name]; k != "" {
		a, b, _ := strings.Cut(k, "/")
		c.Group = a
		if b != "" {
			t = b
		}
	}
	reason := ""
	white := matches(f.white, c.Name)
	switch {
	case matches(f.block, c.Name):
		reason = "频道黑名单"
	case !white && !slices.Contains(f.p.Groups, c.Group):
		reason = "分组 · " + c.Group
	case !white && !slices.Contains(f.p.Types, t):
		reason = "类型 · " + t
	case !white && c.Group == "地方台" && len(f.local) > 0 && !matches(f.local, c.Name+" "+g) && !(gd.MatchString(c.Name) && matches(f.local, "广东")):
		reason = "地区范围"
	}
	return c, t, reason
}
func (f filter) reject(o Source, x Raw) string {
	if o.Off {
		return "来源已禁用"
	}
	kind := "自定义"
	if o.Builtin {
		kind = "内置"
	}
	if !slices.Contains(f.p.Origins, kind) {
		return "来源类型"
	}
	if !valid(x.URL) {
		if !o.File || !trusted(x.URL, o.Trust) {
			return "地址或协议不支持"
		}
		if !slices.Contains(f.p.Networks, "局域网") {
			return "局域网未开启"
		}
	} else if !slices.Contains(f.p.Networks, "公网") {
		return "公网未开启"
	}
	if skip.MatchString(x.URL) || skip.MatchString(x.Name) {
		return "不兼容版本或格式"
	}
	h := host(x.URL)
	for _, v := range []string{x.URL, h, x.Name + "@" + h, o.Name, o.ID} {
		if matches(f.deny, v) {
			return "线路黑名单"
		}
	}
	if ip := net.ParseIP(h); ip != nil && ((f.p.IP == "IPv4" && ip.To4() == nil) || (f.p.IP == "IPv6" && ip.To4() != nil)) {
		return "IP 版本"
	}
	if strings.Contains(strings.Split(x.URL, "?")[0], ".m3u8") && !slices.Contains(f.p.Protocols, "HLS") {
		return "线路协议"
	}
	return ""
}
func priority(o Source) int {
	switch o.Priority {
	case "优先":
		return 2
	case "备用":
		return 0
	}
	return 1
}
func (s *Service) scan(o Source, rows []Raw, f filter, write bool, seen map[string]bool) (Stat, []Detail) {
	st := s.Stats[o.ID]
	st.Count = len(rows)
	st.Accepted = 0
	st.Duplicate = 0
	st.New = 0
	st.Added = 0
	st.Reasons = map[string]int{}
	var out []Detail
	unique := map[string]bool{}
	for _, x := range rows {
		c := s.mapped(f, o, x)
		if write && byID[c.ID].ID == "" {
			_, manual := f.alias[x.Name]
			if manual || special(x.Name) || x.Hint != "" {
				s.protected[c.ID] = true
			}
		}
		if !write && !s.Book.Separate[pair(c.ID, rules150[folded(c.Name)].Target)] {
			if r := rules150[folded(c.Name)]; r.Auto && byID[c.ID].ID == "" && !special(x.Name) && x.Hint == "" && f.alias[x.Name] == "" && f.fix[c.Name] == "" && !s.protected[c.ID] {
				c = byID[r.Target]
			}
		}
		id := c.ID
		c, t, why := f.classify(c, x.Group)
		if !unique[id] && s.catalog[id].ID == "" {
			st.New++
		}
		unique[id] = true
		if write {
			if s.catalog[id].ID == "" || s.excluded[id] != "" && why == "" {
				s.catalog[id] = c
				s.excluded[id] = why
				s.types[id] = t
			}
			if x.Logo != "" && len(s.logoSources[id]) < 5 {
				s.logoSources[id] = appendUnique(s.logoSources[id], x.Logo)
			}
			s.owners[id] = appendUnique(s.owners[id], o.ID)
			if c.Group == "地方台" {
				s.areas[id] = x.Group
			}
		}
		if why == "" {
			why = f.reject(o, x)
		}
		key := id + x.URL
		if why == "" && seen[key] {
			why = "重复线路"
			st.Duplicate++
		}
		if why == "" {
			seen[key] = true
			st.Accepted++
			if write {
				s.Pool[id] = append(s.Pool[id], Candidate{id, x.URL, o.ID})
			} else if !slices.ContainsFunc(s.Pool[id], func(v Candidate) bool { return v.URL == x.URL }) {
				st.Added++
			}
		} else {
			st.Reasons[why]++
		}
		if !write {
			basis := "名称与来源分组关键词"
			switch {
			case f.fix[c.Name] != "":
				basis = "手动修正"
			case f.alias[x.Name] != "":
				basis = "手动别名"
			case byID[id].ID != "":
				basis = "内置目录"
			case c.Group == "未分类":
				basis = "未匹配"
			case c.Group == "地方台":
				basis = "地区关键词"
			}
			out = append(out, Detail{id, c.Name, c.Group, host(x.URL), why, x.Name, x.Group, t, basis})
		}
	}
	st.Unique = len(unique)
	return st, out
}
func appendUnique(a []string, v string) []string {
	if !slices.Contains(a, v) {
		return append(a, v)
	}
	return a
}
func (s *Service) rebuild() {
	s.buildCatalog(true)
}
func (s *Service) buildCatalog(allowAuto bool) {
	s.protected = map[string]bool{}
	f := compile(s.Policy)
	s.logoSources = map[string][]string{}
	s.Pool = map[string][]Candidate{}
	s.catalog = map[string]Channel{}
	s.types = map[string]string{}
	s.excluded = map[string]string{}
	s.areas = map[string]string{}
	s.owners = map[string][]string{}
	s.order = nil
	for _, c := range cfg.Channels {
		s.catalog[c.ID], s.types[c.ID], s.excluded[c.ID] = f.classify(c, "")
		s.order = append(s.order, c.ID)
	}
	inputs := slices.Clone(s.Inputs)
	sort.SliceStable(inputs, func(i, j int) bool { return priority(inputs[i]) > priority(inputs[j]) })
	seen := map[string]bool{}
	for _, o := range inputs {
		if o.Guide {
			continue
		}
		if o.Off {
			st := s.Stats[o.ID]
			st.Accepted = 0
			s.Stats[o.ID] = st
			continue
		}
		st, _ := s.scan(o, s.raw[o.ID], f, true, seen)
		s.Stats[o.ID] = st
	}
	for id, c := range s.Known {
		if s.resolveID(id) != id {
			continue
		}
		if s.catalog[id].ID == "" {
			s.catalog[id], s.types[id], s.excluded[id] = f.classify(c, "")
		}
	}
	var dynamic []string
	for id := range s.catalog {
		if byID[id].ID == "" {
			dynamic = append(dynamic, id)
		}
	}
	sort.Slice(dynamic, func(i, j int) bool { return s.catalog[dynamic[i]].Name < s.catalog[dynamic[j]].Name })
	s.registerIDs(dynamic)
	if allowAuto && s.autoJoins(dynamic, f) {
		s.buildCatalog(false)
		if len(s.guides) > 0 {
			s.combine()
		}
		return
	}
	s.oldIDs = map[string][]string{}
	for id, j := range s.Book.Links {
		s.oldIDs[j.Target] = append(s.oldIDs[j.Target], id, s.publicID(id))
		c := s.catalog[j.Target]
		c.Aliases = appendUnique(slices.Clone(c.Aliases), j.From.Name)
		s.catalog[j.Target] = c
	}
	for k := range s.oldIDs {
		slices.Sort(s.oldIDs[k])
	}
	s.syncDefault()
	s.order = append(s.order, dynamic...)
	for id, rec := range s.Records {
		if s.resolveID(id) != id {
			continue
		}
		items := map[string]Candidate{}
		for _, v := range s.Pool[id] {
			items[v.URL] = v
		}
		var kept []Route
		for _, r := range rec.Routes {
			if v, ok := items[r.URL]; ok {
				r.Candidate = v
				kept = append(kept, r)
			}
		}
		if len(kept) == 0 && len(rec.Routes) > 0 {
			rec.Checked = 0
		}
		rec.Routes = s.ranked(id, kept)
		s.Records[id] = rec
	}
}
func (s *Service) prepare(ctx context.Context, o Source, b []byte) (Prepared, error) {
	p := Prepared{Source: o, At: now()}
	if o.ID == "seed" {
		p.Rows = convert(seeds())
		return p, nil
	}
	if !o.File {
		if !strings.HasPrefix(o.URL, "https://") || !valid(o.URL) {
			return p, fmt.Errorf("订阅需使用公网 HTTPS 地址")
		}
		var e error
		b, _, e = fetch(ctx, o.URL, 15<<20)
		if e != nil {
			return p, e
		}
	} else if len(b) == 0 {
		b, _ = os.ReadFile(filepath.Join(s.data, "upload-"+o.ID))
	}
	if len(b) == 0 || len(b) > 15<<20 {
		return p, fmt.Errorf("请提供不超过 15 MB 的文件")
	}
	if o.File {
		p.Data = b
	}
	if o.Guide {
		s.RLock()
		ids := map[string]string{}
		for id, c := range s.catalog {
			ids[normal(c.Name)] = id
			ids[id] = id
			ids[s.publicID(id)] = id
			for _, k := range s.oldIDs[id] {
				ids[k] = id
			}
			for _, n := range c.Aliases {
				ids[normal(n)] = id
			}
		}
		s.RUnlock()
		mapping := pairs(o.Mapping)
		resolve := func(n string) string {
			if k := mapping[n]; k != "" {
				n = k
			}
			if v := ids[n]; v != "" {
				return v
			}
			if v := ids[normal(n)]; v != "" {
				return v
			}
			return match(n)
		}
		var e error
		p.Meta = map[string]MatchInfo{}
		p.Guide, e = parseGuide(b, resolve, mapping, p.Meta)
		if e != nil || len(p.Guide) == 0 {
			return p, fmt.Errorf("没有匹配到有效期内的 XMLTV 节目，请检查映射或日期")
		}
	} else {
		p.Rows = parseRaw(b)
		if len(p.Rows) == 0 || !slices.ContainsFunc(p.Rows, func(x Raw) bool { return valid(x.URL) || o.File && trusted(x.URL, o.Trust) }) {
			return p, fmt.Errorf("没有有效的频道条目")
		}
	}
	return p, nil
}
func (s *Service) apply(p Prepared) error {
	o := p.Source
	if o.File {
		path := filepath.Join(s.data, "upload-"+o.ID)
		if e := os.WriteFile(path+".tmp", p.Data, 0600); e != nil {
			return e
		}
		if e := os.Rename(path+".tmp", path); e != nil {
			return e
		}
	}
	st := Stat{At: now(), Good: now(), State: "成功", Count: len(p.Rows)}
	if o.Guide {
		if e := atomic(s.cache(o), p.Guide); e != nil {
			return e
		}
		s.guides[o.ID] = p.Guide
		s.GuideMeta[o.ID] = p.Meta
		st.Count = len(p.Guide)
		for _, a := range p.Guide {
			st.Programs += len(a)
		}
	} else {
		if o.ID != "seed" {
			if e := atomic(s.cache(o), p.Rows); e != nil {
				return e
			}
		}
		s.raw[o.ID] = p.Rows
	}
	s.Stats[o.ID] = st
	return nil
}
func (s *Service) refreshInputs(ctx context.Context, guide bool, only []string) {
	s.RLock()
	inputs := slices.Clone(s.Inputs)
	s.RUnlock()
	var wg sync.WaitGroup
	sem := make(chan bool, 4)
	for _, o := range inputs {
		if o.Off || o.Guide != guide || len(only) > 0 && !slices.Contains(only, o.ID) {
			continue
		}
		if ctx.Err() != nil || (!guide && !s.waitPlayback(ctx)) {
			break
		}
		sem <- true
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			sub, stop := context.WithTimeout(ctx, 40*time.Second)
			defer stop()
			p, e := s.prepare(sub, o, nil)
			s.Lock()
			defer s.Unlock()
			if ctx.Err() != nil {
				return
			}
			if e == nil {
				e = s.apply(p)
			}
			st := s.Stats[o.ID]
			if e != nil {
				st.At = now()
				s.Job.SourceFailures++
				st.State = e.Error()
				if st.Good != 0 || len(s.raw[o.ID]) > 0 {
					st.State += " · 使用缓存"
				}
				s.Stats[o.ID] = st
			}
			s.log(Log{Kind: "来源", Target: o.ID, Name: o.Name, Message: st.State, Done: st.Count})
		}()
	}
	wg.Wait()
	s.Lock()
	defer s.Unlock()
	if guide && len(s.guides) > 0 {
		s.combine()
	} else if !guide {
		s.rebuild()
	}
	s.save()
}
func (s *Service) combine() {
	m := map[string][]Show{}
	s.guideOwner = map[string]string{}
	s.guideKeys = map[string]string{}
	rank := map[string]int{}
	for _, o := range s.Inputs {
		if !o.Guide || o.Off {
			continue
		}
		for rawID, ls := range s.guides[o.ID] {
			id := s.resolveID(rawID)
			if len(ls) == 0 || ls[len(ls)-1].Stop < now() {
				continue
			}
			k := 1 + priority(o)*3
			if o.ID != "g0" {
				k++
			}
			if s.GuideMeta[o.ID][rawID].Basis == "手动映射" {
				k += 100
			}
			if rawID == id {
				k++
			}
			if k > rank[id] || (k == rank[id] && s.guideOwner[id] == o.ID && rawID < s.guideKeys[id]) {
				s.guideKeys[id] = rawID
				s.guideOwner[id] = o.ID
				m[id] = ls
				rank[id] = k
			}
		}
	}
	s.Shows = m
	atomic(filepath.Join(s.data, "guide.json"), m)
}
