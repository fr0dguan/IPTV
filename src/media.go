package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var ff, _ = exec.LookPath("ffmpeg")
var client = &http.Client{Transport: &http.Transport{MaxIdleConns: 32, MaxConnsPerHost: 8, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 6 * time.Second, ResponseHeaderTimeout: 10 * time.Second, DialContext: publicDial},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || !valid(req.URL.String()) {
			return errors.New("无效跳转")
		}
		return nil
	}}

func publicDial(ctx context.Context, network, addr string) (net.Conn, error) {
	h, portNum, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, h)
	if e != nil {
		return nil, e
	}
	for _, ip := range ips {
		p := policyFor(ctx)
		if !public(ip.IP) || p.IP == "IPv4" && ip.IP.To4() == nil || p.IP == "IPv6" && ip.IP.To4() != nil {
			continue
		}
		dialer := net.Dialer{Timeout: time.Duration(p.Connect) * time.Second}
		c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.IP.String(), portNum))
		if err == nil {
			return c, nil
		}
	}
	return nil, errors.New("连接失败")
}

type policyKey struct{}
type localKey struct{}

func policyFor(ctx context.Context) Policy {
	if p, ok := ctx.Value(policyKey{}).(Policy); ok {
		return p
	}
	return defaults()
}
func localContext(ctx context.Context, v string) context.Context {
	if valid(v) {
		return ctx
	}
	u, e := url.Parse(v)
	if e == nil && trusted(v, u.Host) {
		return context.WithValue(ctx, localKey{}, u.Host)
	}
	return ctx
}
func get(ctx context.Context, s string) (*http.Response, error) {
	target, _ := ctx.Value(localKey{}).(string)
	cl := client
	if target != "" && trusted(s, target) {
		cl = &http.Client{Transport: &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 8 * time.Second}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 4 || !trusted(r.URL.String(), target) {
				return errors.New("跳转越界")
			}
			return nil
		}}
	} else if !valid(s) {
		return nil, errors.New("地址格式不支持")
	}
	r, e := http.NewRequestWithContext(ctx, "GET", s, nil)
	if e != nil {
		return nil, errors.New("地址无效")
	}
	r.Header.Set("User-Agent", "VLC/3.0.21 LibVLC/3.0.21")
	res, e := cl.Do(r)
	if e != nil {
		if ctx.Err() != nil {
			return nil, errors.New("请求超时")
		}
		return nil, errors.New("连接失败")
	}
	if res.StatusCode != 200 && res.StatusCode != 206 {
		res.Body.Close()
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return res, nil
}
func fetch(ctx context.Context, s string, limit int64) ([]byte, string, error) {
	res, e := get(ctx, s)
	if e != nil {
		return nil, "", e
	}
	defer res.Body.Close()
	buf, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || len(buf) == 0 || int64(len(buf)) > limit {
		return nil, "", errors.New("响应不完整或超限")
	}
	return buf, res.Request.URL.String(), nil
}

type List struct {
	Base     string
	Lines    []string
	URLs     []string
	Master   bool
	Init     string
	Dur      float64
	Seq      int64
	AltAudio string
}

var uri = regexp.MustCompile(`URI="([^"]+)"`)

func abs(base, s string) string {
	u, e := url.Parse(base)
	if e != nil {
		return ""
	}
	v, e := u.Parse(s)
	if e != nil || !valid(v.String()) && !(trusted(base, u.Host) && trusted(v.String(), u.Host)) {
		return ""
	}
	return v.String()
}
func parseHLS(data []byte, base string) (List, error) {
	m := List{Base: base, Seq: -1}
	s := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if !strings.HasPrefix(s, "#EXTM3U") {
		return m, errors.New("未返回 HLS")
	}
	for _, raw := range strings.Split(s, "\n") {
		l := strings.TrimSpace(raw)
		if l == "" {
			continue
		}
		m.Lines = append(m.Lines, l)
		switch {
		case strings.HasPrefix(l, "#EXT-X-STREAM-INF:"):
			m.Master = true
		case strings.HasPrefix(l, "#EXT-X-MEDIA-SEQUENCE:"):
			m.Seq, _ = strconv.ParseInt(strings.TrimPrefix(l, "#EXT-X-MEDIA-SEQUENCE:"), 10, 64)
		case strings.HasPrefix(l, "#EXTINF:"):
			d, _, _ := strings.Cut(l[8:], ",")
			m.Dur, _ = strconv.ParseFloat(d, 64)
		case strings.HasPrefix(l, "#EXT-X-ENDLIST"):
			return m, errors.New("已结束或点播")
		case strings.HasPrefix(l, "#EXT-X-BYTERANGE"):
			return m, errors.New("暂不支持分段范围")
		case strings.HasPrefix(l, "#EXT-X-KEY:") || strings.HasPrefix(l, "#EXT-X-SESSION-KEY:"):
			if !strings.Contains(l, "METHOD=NONE") {
				return m, errors.New("加密节目")
			}
		case strings.HasPrefix(l, "#EXT-X-MAP:"):
			if a := uri.FindStringSubmatch(l); len(a) > 1 {
				m.Init = abs(base, a[1])
			}
		case strings.HasPrefix(l, "#EXT-X-MEDIA:") && strings.Contains(l, "TYPE=AUDIO"):
			if a := uri.FindStringSubmatch(l); len(a) > 1 && (m.AltAudio == "" || strings.Contains(l, "DEFAULT=YES")) {
				m.AltAudio = abs(base, a[1])
			}
		case !strings.HasPrefix(l, "#"):
			u := abs(base, l)
			if u == "" {
				return m, errors.New("无效媒体路径")
			}
			m.URLs = append(m.URLs, u)
		}
	}
	if len(m.URLs) == 0 || len(m.URLs) > 400 || (!m.Master && (m.Dur <= 0 || math.IsNaN(m.Dur) || m.Dur > 90)) {
		return m, errors.New("无有效直播分片")
	}
	return m, nil
}
func readList(ctx context.Context, s string) (List, error) {
	b, base, e := fetch(ctx, s, 1<<20)
	if e != nil {
		return List{}, e
	}
	return parseHLS(b, base)
}
func leaf(ctx context.Context, u string) (List, error) {
	var au string
	for i := 0; i < 4; i++ {
		m, e := readList(ctx, u)
		if e != nil {
			return m, e
		}
		if !m.Master {
			m.AltAudio = au
			return m, nil
		}
		if m.AltAudio != "" {
			au = m.AltAudio
		}
		u = m.URLs[0]
	}
	return List{}, errors.New("清单嵌套过多")
}
func tsMedia(data []byte) bool {
	// Check 188-byte packet alignment and a PAT/PMT video entry or video PES header.
	for off := 0; off < min(188*5, len(data)-188*6); off++ {
		if data[off] != 0x47 || data[off+188] != 0x47 || data[off+376] != 0x47 {
			continue
		}
		matches, video := 0, false
		for i := off; i+188 <= len(data); i += 188 {
			p := data[i : i+188]
			if p[0] != 0x47 {
				break
			}
			matches++
			if p[1]&64 == 0 || p[3]&16 == 0 {
				continue
			}
			pos := 4
			if p[3]&32 != 0 {
				pos += int(p[4]) + 1
			}
			if pos+4 > 188 {
				continue
			}
			if p[pos] == 0 && p[pos+1] == 0 && p[pos+2] == 1 && p[pos+3]&0xf0 == 0xe0 {
				video = true
			}
			if matches > 16 && video {
				return true
			}
		}
		if matches > 16 && video {
			return true
		}
	}
	return false
}

type Sample struct {
	Width, Height                    int
	Codec, Audio, IP, Protocol, Slow string
	Interlaced                       bool
	FPS                              float64
	Bytes                            int64
	Speed                            float64
	Rate                             float64
	Latency                          int64
	Sig, Check                       string
}

func check(ctx context.Context, u, prev string) (Sample, error) {
	p := policyFor(ctx)
	start := time.Now()
	s := Sample{Protocol: "HLS"}
	ctx = localContext(ctx, u)
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(in httptrace.GotConnInfo) {
		if h, _, err := net.SplitHostPort(in.Conn.RemoteAddr().String()); err == nil {
			if net.ParseIP(h).To4() != nil {
				s.IP = "IPv4"
			} else {
				s.IP = "IPv6"
			}
		}
	}})
	res, e := get(ctx, u)
	if e != nil {
		return s, e
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	head, _ := rd.Peek(564)
	direct := len(head) > 376 && head[0] == 0x47 && head[188] == 0x47 && head[376] == 0x47
	var data io.Reader = rd
	var m List
	var init []byte
	var med string
	t := start
	if direct {
		s.Protocol = "HTTP-TS"
		s.Latency = time.Since(start).Milliseconds()
	} else {
		b, e := io.ReadAll(io.LimitReader(rd, 1<<20))
		if e != nil {
			return s, errors.New("清单读取失败")
		}
		m, e = parseHLS(b, res.Request.URL.String())
		if e != nil {
			return s, e
		}
		if m.Master {
			audio := m.AltAudio
			m, e = leaf(ctx, m.URLs[0])
			if e != nil {
				return s, e
			}
			if audio != "" {
				m.AltAudio = audio
			}
		}
		s.Latency = time.Since(start).Milliseconds()
		med = m.URLs[len(m.URLs)-1]
		if m.Init != "" {
			if init, _, e = fetch(ctx, m.Init, 1<<20); e != nil {
				return s, e
			}
		}
		t = time.Now()
		res, e = get(ctx, med)
		if e != nil {
			return s, e
		}
		defer res.Body.Close()
		data = res.Body
	}
	if !slices.Contains(p.Protocols, s.Protocol) {
		return s, errors.New("已排除协议")
	}
	if p.IP != "全部" && s.IP != "" && s.IP != p.IP {
		return s, errors.New("IP 版本")
	}
	maxSample := int64(768 << 10)
	if p.Profile == "省资源" {
		maxSample = 256 << 10
	} else if p.Profile == "深度" || ff != "" {
		maxSample = 1536 << 10
	}
	buf, er := io.ReadAll(io.LimitReader(data, maxSample))
	s.Bytes = int64(len(buf))
	elapsed := math.Max(.001, time.Since(t).Seconds())
	if er != nil || len(buf) < 4096 {
		return s, errors.New("分片下载失败")
	}
	s.Speed = math.Round(float64(len(buf))*8/elapsed/10000) / 100
	if !direct && res.ContentLength > 0 {
		s.Rate = math.Round(100*m.Dur*float64(len(buf))/float64(res.ContentLength)/elapsed) / 100
	} else if !direct && int64(len(buf)) < maxSample {
		s.Rate = math.Round(100*m.Dur/elapsed) / 100
	}
	s.Sig = digest(string(buf[:min(len(buf), 32768)]))
	if p.Repeat && s.Sig == prev {
		return s, errors.New("分片重复")
	}
	fmtName := "mpegts"
	s.Check = "TS 视频包"
	if len(init) > 0 && bytes.Contains(buf, []byte("moof")) && bytes.Contains(init, []byte("vide")) {
		fmtName = "mov"
		s.Check = "fMP4 视频轨"
	} else if !tsMedia(buf) {
		return s, errors.New("未发现视频数据")
	}
	if fmtName == "mpegts" {
		inspectTS(&s, buf)
	}
	if ff != "" && p.Profile != "省资源" {
		cmd := exec.CommandContext(ctx, ff, "-nostdin", "-loglevel", "info", "-protocol_whitelist", "pipe", "-threads", "1", "-f", fmtName, "-i", "pipe:0", "-map", "0:v:0", "-vf", "fps=5,scale=48:28,format=gray", "-frames:v", "10", "-threads", "1", "-f", "rawvideo", "pipe:1")
		cmd.Stdin = io.MultiReader(bytes.NewReader(init), bytes.NewReader(buf))
		var metadata bytes.Buffer
		cmd.Stderr = &metadata
		frames, _ := cmd.Output()
		description := strings.Split(metadata.String(), "Stream mapping:")[0]
		readMetadata(&s, description)
		if m.AltAudio != "" {
			s.Audio = "独立音轨"
		} else if p.Silent && s.Audio == "" {
			return s, errors.New("未检测到音轨")
		}
		if len(frames) < 2*48*28 {
			return s, errors.New("未解出连续帧")
		}
		if p.Black && slices.Max(frames) < 24 {
			return s, errors.New("疑似黑屏")
		}
		if p.Freeze && bytes.Equal(frames[:1344], frames[len(frames)-1344:]) {
			return s, errors.New("疑似静帧")
		}
		s.Check = "FFmpeg 解码"
	}
	if m.AltAudio != "" {
		if _, e = leaf(ctx, m.AltAudio); e != nil {
			return s, errors.New("音轨清单失败")
		}
	}
	if direct {
		return s, nil
	}
	// Wait for the live window to advance.
	pause := min(time.Duration((m.Dur+1)*1e9), 13*time.Second) - time.Since(t)
	if pause > 0 {
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return s, errors.New("检测超时")
		}
	}
	after, e := readList(ctx, m.Base)
	if e != nil {
		return s, e
	}
	if after.Seq < m.Seq || (after.Seq == m.Seq && after.URLs[len(after.URLs)-1] == med) {
		return s, errors.New("清单未推进")
	}
	return s, nil
}

var videoInfo = regexp.MustCompile(`Video: ([^ ,]+).*? ([0-9]{2,5})x([0-9]{2,5})`)
var fpsInfo = regexp.MustCompile(`([0-9.]+) fps`)
var audioInfo = regexp.MustCompile(`Audio: ([A-Za-z0-9_]+)`)

func readMetadata(s *Sample, text string) {
	if v := videoInfo.FindStringSubmatch(text); len(v) > 3 {
		s.Width, _ = strconv.Atoi(v[2])
		s.Height, _ = strconv.Atoi(v[3])
		s.Codec = map[string]string{"h264": "H264", "hevc": "H265", "av1": "AV1"}[v[1]]
		if s.Codec == "" {
			s.Codec = "其他"
		}
	}
	if v := fpsInfo.FindStringSubmatch(text); len(v) > 1 {
		s.FPS, _ = strconv.ParseFloat(v[1], 64)
	}
	if v := audioInfo.FindStringSubmatch(text); len(v) > 1 {
		s.Audio = v[1]
	}
	s.Interlaced = strings.Contains(text, "top first") || strings.Contains(text, "bottom first")
}
