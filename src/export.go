package main

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

func has(l *Library, id string) bool {
	return slices.ContainsFunc(l.Items, func(e Entry) bool { return e.ID == id })
}
func (s *Service) syncDefault() {
	s.Settings.Selected = nil
	if l := s.library(s.Default); l != nil {
		for _, e := range l.Items {
			s.Settings.Selected = append(s.Settings.Selected, e.ID)
		}
	}
}
func (s *Service) export(w http.ResponseWriter, r *http.Request) {
	s.RLock()
	defer s.RUnlock()
	name := path.Base(r.URL.Path)
	format := strings.TrimPrefix(path.Ext(name), ".")
	id := s.Default
	legacy := !strings.HasPrefix(r.URL.Path, "/library/")
	if !legacy {
		id = strings.TrimSuffix(name, "."+format)
	}
	if format != "xml" && format != "m3u" && format != "txt" {
		http.NotFound(w, r)
		return
	}
	l := s.library(id)
	if legacy && format == "xml" && r.URL.Query().Get("all") == "1" {
		l = &Library{Include: true}
		for _, id := range s.order {
			if s.excluded[id] == "" {
				l.Items = append(l.Items, Entry{ID: id})
			}
		}
	}
	if l == nil {
		http.NotFound(w, r)
		return
	}
	s.output(w, r, *l, format)
}
func safe(v string) string {
	return strings.NewReplacer("\"", "＂", "\r", " ", "\n", " ", ",", "，").Replace(v)
}

// Direct subscribers receive the actual URL. Exclude known credential
// patterns and unsupported protocols instead of silently proxying them.
var privateStreamPath = regexp.MustCompile(`(?i)/(live|movie|series)/[^/]+/[^/]+/[^/]+/?$|/(token|auth|password|apikey|secret)/`)
var normalizeStreamKey = strings.NewReplacer("_", "", "-", "")
var privateStreamKey = regexp.MustCompile(`(?i)auth|token|passw|signature|secret|credential|cookie|session|apikey|accesskey|userid|username|^key$|^sig$|^pwd$|^user$|^wssecret$|^hdnts$|^hdnea$`)

func directRoute(r Route) bool {
	if (r.Protocol != "HLS" && r.Protocol != "HTTP-TS") || !valid(r.URL) || strings.ContainsAny(r.URL, "#$") {
		return false
	}
	u, err := url.Parse(r.URL)
	if err != nil || strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), "localhost") || privateStreamPath.MatchString(u.Path) || strings.ContainsAny(u.Path, "\r\n") {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k := range q {
		if privateStreamKey.MatchString(normalizeStreamKey.Replace(k)) {
			return false
		}
	}
	return true
}

func (s *Service) subscriptionRoutes(id string, l *Library) []Route {
	rows := s.routes(id, l)
	if l != nil && libraryOutput(l.Output).Transport == "direct" {
		rows = slices.DeleteFunc(rows, func(r Route) bool { return !directRoute(r) })
	}
	return rows
}

func (s *Service) output(w http.ResponseWriter, r *http.Request, l Library, format string) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	fixed := l.ID != ""
	if fixed {
		// Even old subscription links follow the library's saved settings.
		q = url.Values{"scope": {"all"}}
	} else if q.Get("transport") == "direct" {
		l.Output = &Output{"direct"}
	}
	direct := libraryOutput(l.Output).Transport == "direct"
	addr := q.Get("ip")
	if addr == "" {
		addr = s.Settings.LAN
	}
	base := s.baseURL(r, addr)
	if base == "" {
		http.Error(w, "No LAN IPv4", 503)
		return
	}
	scope := q.Get("scope")
	if scope == "" && !l.Include {
		scope = "usable"
	}
	var entries []Entry
	lines := map[string][]Route{}
	for _, e := range l.Items {
		c := s.info(e.ID)
		if c.ID == "" {
			continue
		}
		if e.Name == "" {
			e.Name = c.Name
		}
		if e.Group == "" {
			e.Group = c.Group
		}
		a := s.subscriptionRoutes(e.ID, &l)
		if len(a) == 0 {
			continue
		}
		lines[e.ID] = a
		if scope == "good" || scope == "usable" {
			if now()-s.Records[e.ID].Checked > 86400 || scope == "good" && a[0].Slow != "" {
				continue
			}
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 && format != "xml" && !fixed {
		http.Error(w, "当前导出范围内没有频道", 409)
		return
	}
	switch q.Get("order") {
	case "name":
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	case "group":
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Group < entries[j].Group })
	}
	if format == "xml" {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		s.xmlTV(w, base, entries, r.URL.Query().Get("ids") != "short")
		return
	}
	prefix := base + "/live/"
	guide := base + "/guide.xml"
	opts := url.Values{}
	for _, k := range []string{"scope", "ip", "order", "transport"} {
		if q.Get(k) != "" {
			opts.Set(k, q.Get(k))
		}
	}
	if fixed {
		prefix += l.ID + "/"
		guide = base + "/library/" + l.ID + ".xml"
	} else {
		opts.Set("all", "1")
	}
	opts.Set("ids", "short")
	if len(opts) > 0 {
		guide += "?" + opts.Encode()
	}
	w.Header().Set("Content-Disposition", `attachment; filename="LanIPTV.`+format+`"`)
	if format == "txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
		fmt.Fprint(w, "#EXTM3U")
		if q.Get("epg") != "0" {
			fmt.Fprintf(w, ` x-tvg-url="%s" url-tvg="%s"`, guide, guide)
		}
		fmt.Fprintln(w)
	}
	group := ""
	limit, _ := strconv.Atoi(q.Get("lines"))
	if limit < 1 {
		limit = 10
	}
	for _, e := range entries {
		name := safe(e.Name)
		g := safe(e.Group)
		code := s.publicID(e.ID)
		u := prefix + code + ".m3u8"
		separate := q.Get("separate") == "1"
		routes := lines[e.ID]
		var urls []string
		for i, route := range routes[:min(limit, len(routes))] {
			if direct {
				urls = append(urls, route.URL)
			} else {
				urls = append(urls, u+"?rank="+strconv.Itoa(i+1))
			}
		}
		if format == "txt" && !separate {
			urls = []string{strings.Join(urls, "#")}
		}
		for i, link := range urls {
			label := name
			if separate {
				label += fmt.Sprintf(" · 线路 %d", i+1)
			}
			if format == "txt" {
				if q.Get("group") != "0" && group != g {
					fmt.Fprintf(w, "%s,#genre#\n", g)
					group = g
				}
				if e.Number != "" {
					label = safe(e.Number) + " " + label
				}
				fmt.Fprintf(w, "%s,%s\n", label, link)
				continue
			}
			fmt.Fprintf(w, `#EXTINF:-1 tvg-id="%s" tvg-name="%s"`, code, label)
			if e.Number != "" {
				fmt.Fprintf(w, ` tvg-chno="%s"`, safe(e.Number))
			}
			if q.Get("logo") != "0" {
				fmt.Fprintf(w, ` tvg-logo="%s/logo/%s.png"`, base, code)
			}
			if q.Get("group") != "0" {
				fmt.Fprintf(w, ` group-title="%s"`, g)
			}
			fmt.Fprintf(w, ",%s\n%s\n", label, link)
		}
	}
}
func (s *Service) xmlTV(w io.Writer, base string, a []Entry, compat bool) {
	var public []Entry
	for _, e := range a {
		id := e.ID
		e.ID = s.publicID(id)
		public = append(public, e)
		if !compat {
			continue
		}
		if e.ID != id {
			e.ID = id
			public = append(public, e)
		}
		for _, k := range s.oldIDs[id] {
			e.ID = k
			public = append(public, e)
		}
	}
	a = public
	fmt.Fprintln(w, `<?xml version="1.0" encoding="UTF-8"?><tv>`)
	for _, e := range a {
		fmt.Fprintf(w, `<channel id="%s"><display-name>%s</display-name><icon src="%s/logo/%s.png"/></channel>`+"\n", e.ID, html.EscapeString(e.Name), base, e.ID)
	}
	for _, e := range a {
		for _, x := range s.Shows[s.resolveID(e.ID)] {
			format := func(n int64) string { return time.Unix(n, 0).In(tz).Format("20060102150405 -0700") }
			if x.Stop > now() {
				fmt.Fprintf(w, `<programme channel="%s" start="%s" stop="%s"><title lang="zh">%s</title></programme>`+"\n", e.ID, format(x.Start), format(x.Stop), html.EscapeString(x.Title))
			}
		}
	}
	fmt.Fprintln(w, "</tv>")
}
