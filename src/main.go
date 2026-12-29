package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

var port = "18787"
var localOnly bool
var dir string

type Credential struct {
	Salt string
	Hash []byte
}

func derive(pass, salt string) []byte {
	b, _ := pbkdf2.Key(sha256.New, pass, []byte(salt), 310000, 32)
	return b
}
func writePassword(dir, p string) error {
	if len(p) < 8 || len(p) > 128 {
		return fmt.Errorf("密码需 8–128 字节")
	}
	salt := random()
	return atomic(filepath.Join(dir, "credential.json"), Credential{salt, derive(p, salt)})
}
func main() {
	var setpass, offline, makeSeed, guideCheck, docker bool
	flag.BoolVar(&docker, "docker", false, "enable container configuration and first-run setup")
	flag.StringVar(&dir, "data", "./data", "data directory")
	flag.StringVar(&port, "port", "18787", "HTTP port")
	flag.BoolVar(&localOnly, "local", false, "bind loopback for testing")
	flag.BoolVar(&offline, "manual", false, "do not start scheduler")
	flag.BoolVar(&setpass, "set-password", false, "read admin password from stdin")
	flag.BoolVar(&guideCheck, "check-epg", false, "validate EPG test fixtures")
	flag.BoolVar(&makeSeed, "build-seed", false, "build offline catalog")
	flag.BoolVar(&guideCheck, "check-epg", false, "validate EPG test fixtures")
	flag.Parse()
	if makeSeed {
		seedBuild("../work/data")
		return
	}
	if guideCheck {
		guideTest()
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		log.Fatal(e)
	}
	if setpass {
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 132))
		if e != nil {
			log.Fatal(e)
		}
		if e = writePassword(dir, strings.TrimRight(string(b), "\n\r")); e != nil {
			log.Fatal(e)
		}
		return
	}
	var advertised, setup string
	if docker {
		var err error
		advertised, err = dockerBase(os.Getenv("BASE_URL"))
		if err != nil {
			log.Fatal(err)
		}
		if advertised != "" {
			u, _ := url.Parse(advertised)
			dockerHostIP = u.Hostname()
		}
	}
	if _, e := os.Stat(filepath.Join(dir, "credential.json")); e != nil {
		if !docker {
			log.Fatal("请先在飞牛应用设置中设置管理密码")
		}
		if !os.IsNotExist(e) {
			log.Fatal(e)
		}
		setup = random()[:24]
	}
	s := openService(dir)
	s.advertisedBase, s.setupCode = advertised, setup
	addr := "0.0.0.0:" + port
	if localOnly {
		addr = "127.0.0.1:" + port
	}
	server := http.Server{Addr: addr, Handler: s.handler(), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 50 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 45 * time.Second}
	listener, e := net.Listen("tcp4", addr)
	if e != nil {
		log.Fatal(e)
	}
	if setup != "" {
		log.Printf("云台TV 首次设置初始化码 / Setup code: %s", setup)
	}
	if !offline {
		go s.scheduler()
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-term
		s.Lock()
		if s.cancel != nil {
			s.cancel()
		}
		s.save()
		s.Unlock()
		ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		server.Shutdown(ctx)
	}()
	log.Printf("LanIPTV on %s, ffmpeg=%t", addr, ff != "")
	if e = server.Serve(listener); e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
func addresses() []string {
	var ips []string
	ls, _ := net.InterfaceAddrs()
	for _, a := range ls {
		ip, _, _ := net.ParseCIDR(a.String())
		if ip.To4() != nil && ip.IsPrivate() {
			ips = append(ips, ip.String())
		}
	}
	if localOnly {
		ips = []string{"127.0.0.1"}
	}
	return ips
}
func (s *Service) baseURL(r *http.Request, override string) string {
	if s.advertisedBase != "" {
		return s.advertisedBase
	}
	ips := addresses()
	addr := override
	if !slices.Contains(ips, addr) {
		addr = ""
		if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
			addr, _, _ = net.SplitHostPort(a.String())
		}
	}
	if !slices.Contains(ips, addr) {
		if len(ips) > 0 {
			addr = ips[0]
		} else {
			return ""
		}
	}
	return "http://" + net.JoinHostPort(addr, port)
}
func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, n int, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(n)
	json.NewEncoder(w).Encode(map[string]string{"error": why})
}

var loginLock sync.Mutex
var attempts = map[string][]int64{}

func (s *Service) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	limit := int64(65536)
	if r.URL.Path == "/api/marks" {
		limit = 5 << 20
	} else if r.URL.Path == "/api/preview" {
		limit = 22 << 20
	} else if r.URL.Path == "/api/manage" {
		limit = 4 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	if !sameSiteRequest(r) {
		fail(w, 403, "跨站请求已拒绝，请在浏览器中直接打开云台页面")
		return
	}
	if op == "guard" && r.Method == "GET" {
		issueProof(w, r)
		return
	}
	if r.Method == "POST" && !validPost(r) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]string{"code": "proof_required", "error": "登录校验信息缺失，请刷新页面并确认代理允许 Cookie"})
		return
	}
	if op == "login" && r.Method == "POST" {
		loginLock.Lock()
		defer loginLock.Unlock()
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		attempts[ip] = slices.DeleteFunc(attempts[ip], func(n int64) bool { return n < now()-60 })
		if len(attempts[ip]) >= 8 {
			fail(w, 429, "请在一分钟后重试")
			return
		}
		var in struct{ Password, SetupCode string }
		var cr Credential
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			fail(w, 400, "无效输入")
			return
		}
		if s.setupCode != "" {
			if err := s.initializePassword(in.SetupCode, in.Password); err != nil {
				attempts[ip] = append(attempts[ip], now())
				fail(w, 400, err.Error())
				return
			}
		}
		if !load(filepath.Join(s.data, "credential.json"), &cr) || subtle.ConstantTimeCompare(derive(in.Password, cr.Salt), cr.Hash) != 1 {
			attempts[ip] = append(attempts[ip], now())
			fail(w, 401, "管理密码不正确")
			return
		}
		delete(attempts, ip)
		token := random()
		s.Lock()
		for k, t := range s.sessions {
			if t < now() {
				delete(s.sessions, k)
			}
		}
		s.sessions[token] = now() + 86400
		s.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "laniptv", Value: token, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
		send(w, true)
		return
	}
	c, e := r.Cookie("laniptv")
	s.RLock()
	ok := e == nil && s.sessions[c.Value] > now()
	s.RUnlock()
	if !ok {
		if op == "state" {
			loginLock.Lock()
			setup := s.setupCode != ""
			loginLock.Unlock()
			if setup {
				w.WriteHeader(http.StatusUnauthorized)
				send(w, map[string]any{"setup": true, "error": "请登录"})
				return
			}
		}
		fail(w, 401, "请登录")
		return
	}
	if op == "activity" && r.Method == "GET" {
		s.activity(w, r)
		return
	}
	if op == "progress" && r.Method == "GET" {
		s.progress(w, r)
		return
	}
	if op == "state" && r.Method == "GET" {
		s.summary(w, r)
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "仅允许 POST")
		return
	}
	switch op {
	case "logout":
		s.Lock()
		delete(s.sessions, c.Value)
		s.Unlock()
	case "resume":
		s.Lock()
		if s.Job.Paused {
			s.Job.Force = true
		}
		s.Unlock()
	case "stop":
		s.Lock()
		if s.cancel != nil {
			s.cancel()
		}
		s.Unlock()
	case "selection":
		var set Settings
		if json.NewDecoder(r.Body).Decode(&set) != nil {
			fail(w, 400, "无效输入")
			return
		}
		s.Lock()
		defer s.Unlock()
		l := s.library(s.Default)
		if l == nil {
			fail(w, 404, "默认频道库已删除")
			return
		}
		l.Items = nil
		for _, c := range cfg.Channels {
			if slices.Contains(set.Selected, c.ID) {
				l.Items = append(l.Items, Entry{ID: c.ID})
			}
		}
		s.syncDefault()
		s.save()
	default:
		s.manage(w, r, op)
		return
	}
	send(w, true)
}
func (s *Service) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.api)
	mux.HandleFunc("GET /live/", s.play)
	mux.HandleFunc("GET /media/", s.play)
	mux.HandleFunc("GET /logo/", s.logo)
	mux.HandleFunc("GET /list.m3u", s.export)
	mux.HandleFunc("GET /list.txt", s.export)
	mux.HandleFunc("GET /guide.xml", s.export)
	mux.HandleFunc("GET /library/", s.export)
	mux.HandleFunc("GET /ts/", s.ts.serve)
	web, _ := fs.Sub(files, "web")
	mux.Handle("/", http.FileServer(http.FS(web)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(h)
		if !ip.IsLoopback() && !ip.IsPrivate() {
			http.Error(w, "LAN only", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		s.observeRequest(mux, w, r)
	})
}
