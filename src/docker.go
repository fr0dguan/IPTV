package main

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The NAS is outside the container network but is still a local management host.
var dockerHostIP string

// Only -docker reads BASE_URL. Never infer an advertised address from request headers.
func dockerBase(raw string) (string, error) {
	if raw == "" {
		return "", nil
	} // Host networking uses the native interface selection.
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		strings.TrimSuffix(raw, "/") != u.Scheme+"://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return "", fmt.Errorf("BASE_URL 应为 http(s)://局域网IP[:端口]")
	}
	ip := net.ParseIP(u.Hostname())
	if ip.To4() == nil || !ip.IsPrivate() {
		return "", fmt.Errorf("BASE_URL 需要私有 IPv4 地址")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("BASE_URL 端口无效")
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

// The caller holds loginLock. A code belongs to one process and is never persisted.
func (s *Service) initializePassword(code, password string) error {
	if s.setupCode == "" || subtle.ConstantTimeCompare([]byte(s.setupCode), []byte(code)) != 1 {
		return fmt.Errorf("初始化码无效，请查看容器最近一次启动日志")
	}
	if _, err := os.Lstat(filepath.Join(s.data, "credential.json")); !os.IsNotExist(err) {
		return fmt.Errorf("凭据已存在或不可访问，请检查数据目录并重启")
	}
	if err := writePassword(s.data, password); err != nil {
		return err
	}
	s.setupCode = ""
	return nil
}
