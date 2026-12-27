package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed assets web
var files embed.FS

type Channel struct {
	ID, Name, Group string
	Aliases         []string
}
type Feed struct{ Name, URL string }
type Config struct {
	Channels []Channel
	Feeds    []Feed
	EPG      []string
}
type Candidate struct{ ID, URL, Source string }

var cfg Config
var lookup = map[string]string{}
var byID = map[string]Channel{}
var logos = map[string]bool{}
var strip = regexp.MustCompile(`[\s.\-_/·]|\[[^\]]*\]|[（(][^）)]*[)）]|超高清|高清|标清|1080[pi]|720[pi]|2160p|hd$|频道版$`)
var trad = strings.NewReplacer("臺", "台", "電", "电", "視", "视", "無", "无", "綫", "线", "線", "线", "聞", "闻", "鳳", "凤", "資", "资", "訊", "讯", "國", "国", "華", "华", "東", "东", "衛", "卫", "綜", "综", "藝", "艺", "劇", "剧", "樂", "乐", "澳門", "澳门", "體", "体", "財", "财", "經", "经", "灣", "湾", "亞", "亚", "語", "语", "愛", "爱", "龍", "龙", "歡", "欢", "黃", "黄", "戲", "戏", "時", "时", "風", "风", "黨", "党", "頻", "频", "緯", "纬", "紀", "纪", "錄", "录", "雲", "云", "賽", "赛", "卡通臺", "卡通台", "＋", "+")

func normal(s string) string {
	return strip.ReplaceAllString(strings.ToLower(trad.Replace(strings.TrimSpace(s))), "")
}
func match(s string) string {
	n := normal(s)
	if id := lookup[n]; id != "" {
		return id
	}
	if strings.HasSuffix(n, "4k") {
		return lookup[strings.TrimSuffix(n, "4k")]
	}
	return ""
}
func init() {
	data, _ := files.ReadFile("assets/catalog.json")
	if err := json.Unmarshal(data, &cfg); err != nil {
		panic(err)
	}
	for _, c := range cfg.Channels {
		byID[c.ID] = c
		for _, v := range append([]string{c.Name}, c.Aliases...) {
			lookup[normal(v)] = c.ID
		}
		if _, err := files.ReadFile("assets/logos/" + c.ID + ".png"); err == nil {
			logos[c.ID] = true
		}
	}
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:24] }
func public(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
		return false
	}
	if v := ip.To4(); v != nil {
		return !(v[0] == 0 || v[0] >= 224 || (v[0] == 100 && v[1] >= 64 && v[1] < 128) || (v[0] == 198 && (v[1] == 18 || v[1] == 19)) || (v[0] == 192 && v[1] == 0 && v[2] == 0))
	}
	return ip[0]&0xe0 == 0x20
}
func valid(s string) bool {
	if len(s) > 3000 || strings.ContainsAny(s, "\r\n\t |\\\"") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Hostname() == "" || !(u.Scheme == "https" || u.Scheme == "http") {
		return false
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !public(ip) {
		return false
	}
	return true
}

var attr = regexp.MustCompile(`(?i)tvg-(?:name|id)="([^"]+)"`)
var skip = regexp.MustCompile(`(?i)/live/[^/]{7,}/[^/]{7,}/[0-9]+\.|/udp/|/rtp/|北美|新加坡|马来西亚|海外版|加拿大|澳洲版|美洲版翡翠|jade_twn|/wlt/|/inews.m3u8|/j2.m3u8|xxxx|[?&](?:username|password|passwd|pwd)=|\.mpd(?:\?|$)|\.mp4(?:\?|$)|\.flv(?:\?|$)`)

func parse(body []byte, source string) []Candidate {
	out := []Candidate{}
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 4096), 1<<20)
	id := ""
	for sc.Scan() {
		l := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "#EXTINF") {
			id = ""
			if skip.MatchString(l) {
				continue
			}
			id = match(l[strings.LastIndex(l, ",")+1:])
			if id == "" {
				for _, a := range attr.FindAllStringSubmatch(l, -1) {
					if n := match(strings.Split(a[1], "@")[0]); n != "" {
						id = n
						break
					}
				}
			}
			continue
		}
		if strings.HasPrefix(l, "#") {
			continue
		}
		if !strings.HasPrefix(l, "http") {
			name, v, ok := strings.Cut(l, ",")
			id = ""
			if !ok {
				continue
			}
			l = v
			id = match(name)
		}
		if id == "" {
			continue
		}
		for _, raw := range strings.Split(l, "#") {
			u := strings.TrimSpace(strings.Split(raw, "$")[0])
			if !valid(u) || skip.MatchString(u) || seen[id+u] {
				continue
			}
			seen[id+u] = true
			out = append(out, Candidate{id, u, source})
		}
		id = ""
		if len(out) > 15000 {
			break
		}
	}
	return out
}
func host(s string) string {
	u, e := url.Parse(s)
	if e != nil {
		return ""
	}
	return u.Hostname()
}
func merge(lists [][]Candidate) map[string][]Candidate {
	m := map[string][]Candidate{}
	seen := map[string]bool{}
	for idx := 0; ; idx++ {
		more := false
		for _, items := range lists {
			if idx >= len(items) {
				continue
			}
			more = true
			it := items[idx]
			if !seen[it.ID+it.URL] && byID[it.ID].ID != "" && valid(it.URL) {
				seen[it.ID+it.URL] = true
				m[it.ID] = append(m[it.ID], it)
			}
		}
		if !more {
			break
		}
	}
	for id, items := range m {
		hosts := map[string]bool{}
		other := []Candidate{}
		first := []Candidate{}
		for _, it := range items {
			h := host(it.URL)
			if hosts[h] {
				other = append(other, it)
			} else {
				first = append(first, it)
				hosts[h] = true
			}
		}
		m[id] = append(first, other...)
	}
	return m
}
func seeds() []Candidate {
	var list []Candidate
	b, _ := files.ReadFile("assets/seed.json")
	json.Unmarshal(b, &list)
	return list
}
func seedBuild(folder string) {
	lists := [][]Candidate{parse([]byte("翡翠台,http://120.196.235.42:9901/tsfile/live/1006_1.m3u8\n翡翠台,http://cdn5.163189.xyz/163189/fct2\n明珠台,http://cdn5.163189.xyz/163189/mzt\nTVB Plus,http://cdn5.163189.xyz/163189/tvbp"), "内置")}
	for i, f := range []string{"live.m3u", "hk", "fm", "gd", "cn", "tv", "tw", "guardian", "orgcn", "orghk", "orgmo", "orgtw"} {
		data, e := os.ReadFile(filepath.Join(folder, f))
		if e != nil {
			panic(e)
		}
		vals := parse(data, cfg.Feeds[i].Name)
		vals = slices.DeleteFunc(vals, func(c Candidate) bool {
			u, _ := url.Parse(c.URL)
			for k := range u.Query() {
				if !slices.Contains([]string{"id", "channel", "type", "cid", "vid", "live", "ch", "v", "name", "fmt", "quality", "play", "keyid"}, strings.ToLower(k)) {
					return true
				}
			}
			return false
		})
		lists = append(lists, vals)
		fmt.Println(f, len(vals))
	}
	pool := merge(lists)
	var all []Candidate
	stats := map[string]int{}
	for _, c := range cfg.Channels {
		arr := pool[c.ID]
		if len(arr) > 0 {
			stats[c.Group]++
		} else {
			fmt.Print(c.Name, " ")
		}
		all = append(all, arr[:min(16, len(arr))]...)
	}
	fmt.Println("\n", stats, len(all), "jade", len(pool["jade"]), "logos", len(logos))
	b, _ := json.Marshal(all)
	if e := os.WriteFile("assets/seed.json", b, 0644); e != nil {
		panic(e)
	}
}

var tz = time.FixedZone("CST", 8*3600)

func now() int64 { return time.Now().Unix() }
