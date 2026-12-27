package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

func (s *Service) markOwner(id string) string {
	for k, j := range s.Book.Links {
		if j.Target == id && j.Mark == "upload" {
			return k
		}
	}
	return id
}

type Duplicate struct {
	ID, Target, Name, Reason, Kind, Source string
	At                                     int64
}

func similar(name string) string {
	k := qualityTag.ReplaceAllString(folded(name), "")
	return strings.TrimSuffix(k, "频道")
}

// Suggestions never decide identity. A shared address may be a placeholder,
// and the same network can publish different regional editions.
func (s *Service) duplicates() []Duplicate {
	out := []Duplicate{}
	seen := map[string]bool{}
	suggest := func(a, b, reason string) {
		if !legacyKey.MatchString(a) {
			a, b = b, a
		}
		k := pair(a, b)
		if a == b || !legacyKey.MatchString(a) || s.catalog[b].ID == "" || seen[k] || s.Book.Separate[k] || s.isTarget(a) {
			return
		}
		seen[k] = true
		out = append(out, Duplicate{ID: a, Target: b, Name: s.catalog[a].Name, Reason: reason, Kind: "待复核"})
	}
	names, urls := map[string]string{}, map[string]string{}
	for _, id := range s.order {
		c := s.catalog[id]
		if r := rules150[folded(c.Name)]; r.Target != "" {
			suggest(id, r.Target, "目录别名候选，需核对版本")
		}
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			k := similar(n)
			if k == "" {
				continue
			}
			if first := names[k]; first != "" {
				suggest(id, first, "名称近似")
			} else {
				names[k] = id
			}
		}
		for _, v := range s.Pool[id] {
			if first := urls[v.URL]; first != "" {
				suggest(id, first, "共用地址，可能是错标")
			} else {
				urls[v.URL] = id
			}
		}
	}
	for id, j := range s.Book.Links {
		why := "手动合并"
		if j.Auto {
			why = "内置别名自动合并"
		}
		out = append(out, Duplicate{id, j.Target, j.From.Name, why, "已合并", "", j.At})
	}
	for k := range s.Book.Separate {
		a, b, _ := strings.Cut(k, "|")
		if !legacyKey.MatchString(a) {
			a, b = b, a
		}
		out = append(out, Duplicate{ID: a, Target: b, Name: s.info(a).Name, Kind: "保持独立"})
	}
	for k, b := range s.Book.Scoped {
		source, a, _ := strings.Cut(k, "|")
		out = append(out, Duplicate{ID: a, Target: b, Name: s.info(a).Name, Kind: "来源修正", Source: source})
	}
	slices.SortStableFunc(out, func(a, b Duplicate) int {
		if a.Kind == "已合并" && b.Kind == "已合并" && a.At == b.At {
			return cmp.Compare(s.Book.Links[b.ID].Order, s.Book.Links[a.ID].Order)
		}
		if a.At != b.At {
			return int(b.At - a.At)
		}
		return strings.Compare(a.Name+a.Target, b.Name+b.Target)
	})
	return out
}

func (s *Service) editIdentity(x Request) error {
	id, to := x.ID, x.Key
	k := pair(id, to)
	switch x.Mode {
	case "merge":
		if len(x.IDs) == 0 || len(x.IDs) != len(x.Targets) || len(x.IDs) > 200 {
			return fmt.Errorf("请选择 1 至 200 组频道")
		}
		for i, a := range x.IDs {
			b := x.Targets[i]
			if s.Book.Separate[pair(a, b)] {
				return fmt.Errorf("请先取消保持独立")
			}
			if e := s.link(a, b, false); e != nil {
				return e
			}
		}
	case "undo":
		return s.unlink(id)
	case "allow":
		delete(s.Book.Separate, k)
	case "unmap":
		delete(s.Book.Scoped, scopeKey(x.Token, id))
	case "skip", "scope":
		if !legacyKey.MatchString(id) || s.catalog[id].ID == "" || s.catalog[to].ID == "" || id == to {
			return fmt.Errorf("频道已变化，请刷新")
		}
		s.Known[id] = s.catalog[id]
		if byID[to].ID == "" {
			s.Known[to] = s.catalog[to]
		}
		if x.Mode == "skip" {
			s.Book.Separate[k] = true
			return nil
		}
		if !slices.Contains(s.owners[id], x.Token) || s.input(x.Token) == nil {
			return fmt.Errorf("来源不匹配")
		}
		s.Book.Scoped[scopeKey(x.Token, id)] = to
	default:
		return fmt.Errorf("未知频道操作")
	}
	return nil
}
