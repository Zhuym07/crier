// Command crierd runs Crier as a long-lived service for a LAN box or container:
// it keeps polling the configured sources, prints to a network printer, and
// serves the same interface over HTTP so it can be configured from a browser.
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Zhuym07/crier/internal/crier"
)

func main() {
	addr := flag.String("addr", envOr("CRIER_ADDR", "127.0.0.1:8787"), "监听地址，例如 0.0.0.0:8787")
	webDir := flag.String("web", "web", "静态界面所在目录")
	flag.Parse()

	svc, err := crier.Open()
	if err != nil {
		log.Fatalf("打开配置失败: %v", err)
	}

	// The container supplies its password through the environment on first boot
	// so the browser UI is reachable before anything has been configured.
	if password := strings.TrimSpace(os.Getenv("CRIER_WEB_PASSWORD")); password != "" {
		cfg := svc.Config()
		if cfg.WebPassword != password {
			cfg.WebPassword = password
			if err := svc.Save(cfg); err != nil {
				log.Fatalf("保存访问口令失败: %v", err)
			}
		}
	}

	password := svc.Config().WebPassword
	if password == "" && !loopbackOnly(*addr) {
		log.Fatalf("未设置访问口令却监听在 %s：请在 settings.json 里填写 webPassword，或设置环境变量 CRIER_WEB_PASSWORD", *addr)
	}

	index, err := loadIndex(*webDir)
	if err != nil {
		log.Fatalf("读取界面失败: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go svc.Start(ctx)

	server := &http.Server{
		Addr:              *addr,
		Handler:           routes(svc, password, *webDir, index),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	log.Printf("传令 Crier %s 正在 %s 上运行（界面目录 %s）", svc.CurrentVersion(), *addr, *webDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务退出: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// loopbackOnly reports whether the listen address stays on this machine, which
// is the only case where running without a password is acceptable.
func loopbackOnly(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loadIndex reads the shell HTML and injects the fetch bridge ahead of app.js,
// so the desktop build never needs to know this file exists.
func loadIndex(dir string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		return nil, err
	}
	const anchor = `<script src="app.js"></script>`
	bridge := `<script src="bridge.js"></script>` + "\n" + anchor
	html := string(raw)
	if !strings.Contains(html, anchor) {
		return nil, errMissingAppScript
	}
	return []byte(strings.Replace(html, anchor, bridge, 1)), nil
}

// sessionToken is derived from the password, so changing the password in the
// config invalidates every existing browser session without storing anything.
func sessionToken(password string) string {
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write([]byte("crier-session-v1"))
	return hex.EncodeToString(mac.Sum(nil))
}

func authenticated(r *http.Request, password string) bool {
	if password == "" {
		return true
	}
	cookie, err := r.Cookie("crier_session")
	if err != nil {
		return false
	}
	want := sessionToken(password)
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(want)) == 1
}
