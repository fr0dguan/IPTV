package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Keep the original digest as storage key. Public numbers are local, immutable
// and never recycled, even for channels missing from the latest feed.
type IdentityBook struct {
	Next     int
	Codes    map[string]string
	Links    map[string]Join
	Separate map[string]bool
	Scoped   map[string]string
}
type MemberBackup struct {
	Entry     Entry
	Index     int
	HadTarget bool
}
type Join struct {
	From      Channel
	Target    string
	Auto      bool
	At        int64
	Order     int64
	Members   map[string]MemberBackup
	Focus     *Watch
	HadFocus  bool
	Pin, Mark string
	Disabled  []string
	Points    []Point
}
type AliasRule struct {
	Name, Target string
	Auto         bool
}

var rules150 = map[string]AliasRule{}
var legacyKey = regexp.MustCompile("^d[0-9a-f]{24}$")
var codePattern = regexp.MustCompile("^d[0-9]{5,}$")
var technical = regexp.MustCompile("(?i)\\((?:[0-9]{3,4}[pi]|hd|fhd|sd)\\)|\\[(?:not 24/7|geo-blocked)\\]")

func special(n string) bool { return variant.MatchString(technical.ReplaceAllString(n, "")) }

var variant = regexp.MustCompile("(?i)海外|北美|美洲|欧洲版|歐洲版|国际版|國際版|澳洲|加拿大|马来|新加坡|时移|回看|重播|延时|[48]k|[+＋]|\\(|（|\\[")
var qualityTag = regexp.MustCompile("(?i)(超清|全高清|高清|标清|[0-9]{2}fps|[0-9]{3,4}[pi]|fhd|uhd|hd|sd)$")
var moreHan = strings.NewReplacer("實", "实", "萬", "万", "區", "区", "廣", "广", "門", "门", "長", "长", "藍", "蓝", "貴", "贵", "寧", "宁", "麗", "丽", "貓", "猫", "農", "农", "鄉", "乡", "縣", "县", "劇", "剧", "陝", "陕", "蘇", "苏", "慶", "庆", "雜", "杂", "專", "专", "頭", "头", "學", "学", "兒", "儿", "濟", "济", "開", "开", "賓", "宾", "動", "动", "運", "运", "網", "网", "環", "环", "賽", "赛", "爾", "尔", "達", "达", "鏡", "镜", "書", "书", "頻", "频", "訊", "讯", "頻道", "频道")

func folded(n string) string {
	n = strings.Map(func(r rune) rune {
		if r >= 0xff01 && r <= 0xff5e {
			return r - 0xfee0
		}
		if r == 0x3000 {
			return ' '
		}
		return r
	}, n)
	return normal(moreHan.Replace(n))
}
func init() {
	b, e := files.ReadFile("assets/aliases.json")
	var list []AliasRule
	if e != nil || json.Unmarshal(b, &list) != nil {
		panic("别名规则损坏")
	}
	for _, r := range list {
		k := folded(r.Name)
		if rules150[k].Target != "" {
			panic("重复别名 " + k)
		}
		rules150[k] = r
	}
}
func pair(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}
func scopeKey(source, id string) string { return source + "|" + id }
func (s *Service) initIDs(existing bool) {
	if s.Book == nil {
		if existing && s.Schema == 1 {
			dir := filepath.Join(s.data, "backup-1.5-"+time.Now().Format("20060102-150405.000000000"))
			if e := os.Mkdir(dir, 0700); e != nil {
				panic(e)
			}
			files, e := os.ReadDir(s.data)
			if e != nil {
				panic(e)
			}
			for _, f := range files {
				n := f.Name()
				if !f.Type().IsRegular() || !(slices.Contains([]string{".json", ".feed", ".png"}, filepath.Ext(n)) || strings.HasPrefix(n, "upload-")) {
					continue
				}
				b, e := os.ReadFile(filepath.Join(s.data, n))
				if e != nil {
					panic(e)
				}
				if e = os.WriteFile(filepath.Join(dir, n), b, 0600); e != nil {
					panic(e)
				}
			}
			s.log(Log{Kind: "升级", Name: "1.5.0", Message: "已备份旧数据，启用固定短 ID"})
		}
		s.Book = &IdentityBook{Codes: map[string]string{}, Links: map[string]Join{}, Separate: map[string]bool{}, Scoped: map[string]string{}}
	}
	s.indexIDs()
}
func (s *Service) indexIDs() {
	b := s.Book
	if len(b.Codes) != b.Next || b.Codes == nil || b.Links == nil || b.Separate == nil || b.Scoped == nil || b.Next < 0 {
		panic("频道映射不完整")
	}
	s.reverse = map[string]string{}
	for id, k := range b.Codes {
		var n int
		fmt.Sscanf(k, "d%d", &n)
		if !legacyKey.MatchString(id) || !codePattern.MatchString(k) || n < 1 || n > b.Next || fmt.Sprintf("d%05d", n) != k || s.reverse[k] != "" || byID[k].ID != "" {
			panic("频道编号冲突")
		}
		s.reverse[k] = id
	}
	for id, j := range b.Links {
		if b.Codes[id] == "" || j.From.ID != id || !legacyKey.MatchString(id) || j.Target == "" || b.Links[j.Target].Target != "" || byID[j.Target].ID == "" && b.Codes[j.Target] == "" {
			panic("频道合并关系无效")
		}
	}
}
func (s *Service) publicID(id string) string {
	if s.Book != nil {
		if v := s.Book.Codes[id]; v != "" {
			return v
		}
	}
	return id
}
func (s *Service) resolveID(id string) string {
	if k := s.reverse[id]; k != "" {
		id = k
	}
	if s.Book != nil {
		if k := s.Book.Links[id].Target; k != "" {
			return k
		}
	}
	return id
}
func (s *Service) allocate(ids []string) {
	for _, id := range ids {
		if !legacyKey.MatchString(id) || s.Book.Codes[id] != "" {
			continue
		}
		s.Book.Next++
		k := fmt.Sprintf("d%05d", s.Book.Next)
		s.Book.Codes[id] = k
		s.reverse[k] = id
	}
}
func (s *Service) mapped(f filter, o Source, x Raw) Channel {
	c := f.channel(x)
	// An edition added after the plain alias was merged must not inherit it.
	if j := s.Book.Links[c.ID]; j.Auto && special(x.Name) && f.alias[x.Name] == "" {
		c.ID = "d" + digest("edition:"+strings.ToLower(strings.TrimSpace(x.Name)))
		return c
	}
	if byID[c.ID].ID != "" {
		return c
	}
	id := s.resolveID(c.ID)
	if _, manual := f.alias[x.Name]; !manual {
		if target := s.Book.Scoped[scopeKey(o.ID, c.ID)]; target != "" {
			id = s.resolveID(target)
		}
	}
	if id != c.ID {
		if b := byID[id]; b.ID != "" {
			return b
		}
		if b := s.Known[id]; b.ID != "" {
			return b
		}
	}
	return c
}
func (s *Service) registerIDs(dynamic []string) {
	// Sort by full key for reproducible allocation, independent of feed order.
	ids := slices.Clone(dynamic)
	for id := range s.Records {
		ids = append(ids, id)
	}
	for id := range s.Known {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	s.allocate(ids)
}
func (s *Service) autoJoins(dynamic []string, f filter) bool {
	changed := false
	for _, id := range dynamic {
		c := s.catalog[id]
		r := rules150[folded(c.Name)]
		if !r.Auto || byID[r.Target].ID == "" || s.Book.Separate[pair(id, r.Target)] || s.protected[id] || id != "d"+digest(normal(c.Name)) || special(c.Name) {
			continue
		}
		if len(s.owners[id]) == 0 || f.fix[c.Name] != "" || s.isTarget(id) || matches(f.block, c.Name) || matches(f.white, c.Name) {
			continue
		}
		if s.link(id, r.Target, true) == nil {
			changed = true
		}
	}
	return changed
}
func (s *Service) isTarget(id string) bool {
	for _, j := range s.Book.Links {
		if j.Target == id {
			return true
		}
	}
	for _, to := range s.Book.Scoped {
		if to == id {
			return true
		}
	}
	return false
}
func (s *Service) link(id, to string, auto bool) error {
	c, t := s.catalog[id], s.catalog[to]
	if !legacyKey.MatchString(id) || c.ID == "" || t.ID == "" || id == to || s.isTarget(id) || s.resolveID(to) != to || s.resolveID(id) != id {
		return fmt.Errorf("只能合并独立的动态频道，请先撤销关联")
	}
	j := Join{From: c, Target: to, Auto: auto, At: now(), Order: time.Now().UnixNano(), Members: map[string]MemberBackup{}}
	for i := range s.Libraries {
		l := &s.Libraries[i]
		at := slices.IndexFunc(l.Items, func(e Entry) bool { return e.ID == id })
		if at < 0 {
			continue
		}
		l.Updated = max(now(), l.Updated+1)
		had := has(l, to)
		j.Members[l.ID] = MemberBackup{l.Items[at], at, had}
		if had {
			l.Items = slices.Delete(l.Items, at, at+1)
		} else {
			l.Items[at].ID = to
		}
	}
	for _, p := range []*Policy{&s.Policy, s.Pending} {
		if p == nil {
			continue
		}
		at := slices.IndexFunc(p.Focus, func(w Watch) bool { return w.ID == id })
		if at < 0 {
			continue
		}
		w := p.Focus[at]
		j.Focus = &w
		j.HadFocus = slices.ContainsFunc(p.Focus, func(w Watch) bool { return w.ID == to })
		if j.HadFocus {
			p.Focus = slices.Delete(p.Focus, at, at+1)
		} else {
			p.Focus[at].ID = to
		}
	}
	for i, q := range s.Queue {
		if q.Mode == "one" || q.Mode == "quick" || q.Mode == "selected" {
			var ids []string
			for _, k := range strings.Split(q.ID, ",") {
				if k == id {
					k = to
				}
				ids = appendUnique(ids, k)
			}
			s.Queue[i].ID = strings.Join(ids, ",")
		}
	}
	if s.Marks[to] == "" && s.Marks[id] != "" {
		j.Mark = s.Marks[id]
		s.Marks[to] = j.Mark
	}
	rec, old := s.Records[to], s.Records[id]
	urls := map[string]bool{}
	for _, v := range s.Pool[id] {
		urls[v.URL] = true
	}
	for _, v := range old.Routes {
		urls[v.URL] = true
		if !slices.ContainsFunc(rec.Routes, func(a Route) bool { return a.URL == v.URL }) {
			v.ID = to
			rec.Routes = append(rec.Routes, v)
		}
	}
	for u := range urls {
		a, b := digest(id+u), digest(to+u)
		if h, ok := s.History[a]; ok && s.History[b].At < h.At {
			s.History[b] = h
		}
		if s.Disabled[a] && !s.Disabled[b] {
			s.Disabled[b] = true
			j.Disabled = append(j.Disabled, b)
		}
		if s.Pin[id] == a && s.Pin[to] == "" && !s.Disabled[b] {
			s.Pin[to] = b
			j.Pin = b
		}
	}
	if old.Checked > rec.Checked {
		rec.Checked = old.Checked
		rec.Tried = old.Tried
		rec.Failures = old.Failures
	}
	rec.LastGood = max(rec.LastGood, old.LastGood)
	if rec.Checked > 0 || len(rec.Routes) > 0 {
		s.Records[to] = rec
	}
	if len(s.Points[id]) > 0 {
		j.Points = slices.Clone(s.Points[id])
		s.Points[to] = append(s.Points[to], j.Points...)
		slices.SortStableFunc(s.Points[to], func(a, b Point) int { return int(a.At - b.At) })
	}
	s.Known[id] = c
	if byID[to].ID == "" {
		s.Known[to] = t
	}
	s.Book.Links[id] = j
	s.log(Log{Kind: "频道", Channel: to, Name: c.Name, Message: "合并至 " + t.Name})
	return nil
}
func (s *Service) unlink(id string) error {
	j, ok := s.Book.Links[id]
	if !ok {
		return fmt.Errorf("合并关系已变化")
	}
	to := j.Target
	for _, other := range s.Book.Links {
		if other.Target == to && other.Order > j.Order {
			return fmt.Errorf("请先撤销该目标频道最近的一次合并")
		}
	}
	for k, v := range j.Members {
		l := s.library(k)
		if l == nil || has(l, id) {
			continue
		}
		at := slices.IndexFunc(l.Items, func(e Entry) bool { return e.ID == to })
		if at < 0 {
			continue
		}
		l.Updated = max(now(), l.Updated+1)
		if !v.HadTarget {
			l.Items[at].ID = id
		} else {
			l.Items = slices.Insert(l.Items, min(len(l.Items), v.Index), v.Entry)
		}
	}
	if j.Focus != nil {
		p := &s.Policy
		at := slices.IndexFunc(p.Focus, func(w Watch) bool { return w.ID == to })
		if at >= 0 && !j.HadFocus {
			p.Focus[at].ID = id
		} else if at >= 0 {
			p.Focus = append(p.Focus, *j.Focus)
		}
	}
	if j.Pin != "" && s.Pin[to] == j.Pin {
		delete(s.Pin, to)
	}
	if j.Mark != "" && s.Marks[to] == j.Mark {
		delete(s.Marks, to)
	}
	for _, k := range j.Disabled {
		delete(s.Disabled, k)
	}
	for _, pt := range j.Points {
		if i := slices.Index(s.Points[to], pt); i >= 0 {
			s.Points[to] = slices.Delete(s.Points[to], i, i+1)
		}
	}
	delete(s.Book.Links, id)
	s.Book.Separate[pair(id, to)] = true
	s.log(Log{Kind: "频道", Channel: id, Name: j.From.Name, Message: "撤销合并并保持独立"})
	return nil
}
