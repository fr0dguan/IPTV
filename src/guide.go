package main

import (
	"bytes"
	"compress/gzip"

	"encoding/xml"
	"fmt"

	"io"
	"os"

	"sort"
	"strings"

	"time"
)

type Show struct {
	Start, Stop int64
	Title       string
}

func xmlTime(v string) int64 {
	for _, layout := range []string{"20060102150405 -0700", "20060102150405", "200601021504 -0700", "200601021504"} {
		t, e := time.ParseInLocation(layout, v, tz)
		if e == nil {
			return t.Unix()
		}
	}
	return 0
}
func readXML(b []byte) (map[string][]Show, error) {
	return parseXML(b, match, nil)
}
func parseXML(b []byte, resolve func(string) string, mapping map[string]string) (map[string][]Show, error) {
	return parseGuide(b, resolve, mapping, nil)
}

type MatchInfo struct {
	XML, Basis string
	Conflict   bool
}

func parseGuide(b []byte, resolve func(string) string, mapping map[string]string, meta map[string]MatchInfo) (map[string][]Show, error) {
	var in io.Reader = bytes.NewReader(b)
	if bytes.HasPrefix(b, []byte{31, 139}) {
		g, e := gzip.NewReader(in)
		if e != nil {
			return nil, e
		}
		defer g.Close()
		in = g
	}
	dec := xml.NewDecoder(io.LimitReader(in, 110<<20))
	ids := map[string]string{}
	out := map[string][]Show{}
	stamp := now()
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch el.Name.Local {
		case "channel":
			var c struct {
				ID    string   `xml:"id,attr"`
				Names []string `xml:"display-name"`
			}
			if e = dec.DecodeElement(&c, &el); e != nil {
				return nil, e
			}
			basis := "频道 ID"
			ids[c.ID] = resolve(c.ID)
			if mapping[c.ID] != "" {
				basis = "手动映射"
			} else {
				for _, n := range c.Names {
					if id := resolve(n); id != "" {
						ids[c.ID] = id
						basis = "名称或别名"
						break
					}
				}
			}
			if id := ids[c.ID]; id != "" && meta != nil && len(c.ID) <= 320 {
				prev := meta[id]
				conflict := prev.XML != "" && prev.XML != c.ID
				if prev.Basis == "手动映射" && basis != "手动映射" {
					ids[c.ID] = ""
					continue
				}
				if basis == "手动映射" && conflict {
					ids[prev.XML] = ""
					conflict = false
				}
				meta[id] = MatchInfo{c.ID, basis, conflict}
			}
		case "programme":
			var id, st, en string
			for _, attr := range el.Attr {
				switch attr.Name.Local {
				case "channel":
					id = ids[attr.Value]
					if id == "" && mapping[attr.Value] != "" {
						id = resolve(attr.Value)
					}
				case "start":
					st = attr.Value
				case "stop":
					en = attr.Value
				}
			}
			if id == "" || len(out[id]) >= 600 {
				if e = dec.Skip(); e != nil {
					return nil, e
				}
				continue
			}
			var x struct {
				Title string `xml:"title"`
			}
			if e = dec.DecodeElement(&x, &el); e != nil {
				return nil, e
			}
			a, b := xmlTime(st), xmlTime(en)
			if b > stamp-3600 && a > 0 && a < b && a < stamp+5*86400 && x.Title != "" && len(x.Title) < 1024 {
				out[id] = append(out[id], Show{a, b, strings.TrimSpace(x.Title)})
			}
		}
	}
	for id, v := range out {
		sort.Slice(v, func(i, j int) bool { return v[i].Start < v[j].Start })
		rows := []Show{}
		for _, x := range v {
			if len(rows) == 0 || rows[len(rows)-1].Stop <= x.Start {
				rows = append(rows, x)
			}
		}
		out[id] = rows
	}
	return out, nil
}
func guideTest() {
	for _, f := range []string{"e.xml.gz", "HK.full.gz", "TW.full.gz"} {
		b, _ := os.ReadFile("../work/data/" + f)
		g, e := readXML(b)
		fmt.Println(f, len(g), e, len(g["jade"]), len(g["cctv1"]))
	}
}
