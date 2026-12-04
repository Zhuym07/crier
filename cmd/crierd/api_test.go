package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zhuym07/crier/internal/crier"
)

// newService opens a service in a throwaway config directory.
func newService(t *testing.T) *crier.Service {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	svc, err := crier.Open()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func newServer(t *testing.T, password string) (*httptest.Server, *crier.Service) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"),
		[]byte("<html><body>\n<script src=\"app.js\"></script>\n</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	index, err := loadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newService(t)
	server := httptest.NewServer(routes(svc, password, dir, index))
	t.Cleanup(server.Close)
	return server, svc
}

func post(t *testing.T, server *httptest.Server, path, body string, cookie *http.Cookie) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

// noRedirect keeps the login response visible: the success path is a 303 and
// following it would just re-request "/" without the new cookie.
var noRedirect = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func postForm(t *testing.T, server *httptest.Server, path, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := noRedirect.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestBridgeIsInjectedBeforeAppScript(t *testing.T) {
	dir := t.TempDir()
	index := "<html><body>\n<script src=\"app.js\"></script>\n</body></html>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	html, err := loadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, `src="bridge.js"`) {
		t.Fatal("bridge script missing")
	}
	if strings.Index(text, "bridge.js") > strings.Index(text, "app.js") {
		t.Fatal("bridge must load before app.js")
	}
}

func TestSessionTokenDependsOnPassword(t *testing.T) {
	if sessionToken("a") == sessionToken("b") {
		t.Fatal("different passwords must give different tokens")
	}
	if sessionToken("a") != sessionToken("a") {
		t.Fatal("token must be stable for the same password")
	}
}

func TestLoopbackOnly(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8787":    true,
		"[::1]:8787":        true,
		"localhost:8787":    true,
		"0.0.0.0:8787":      false,
		":8787":             false,
		"192.168.31.5:8787": false,
	}
	for addr, want := range cases {
		if got := loopbackOnly(addr); got != want {
			t.Fatalf("loopbackOnly(%q) = %v, want %v", addr, got, want)
		}
	}
}

func TestLoginGate(t *testing.T) {
	server, _ := newServer(t, "secret")

	if response, err := http.Get(server.URL + "/"); err != nil {
		t.Fatal(err)
	} else {
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("anonymous / = %d, want 401", response.StatusCode)
		}
	}
	if response, err := http.Get(server.URL + "/healthz"); err != nil {
		t.Fatal(err)
	} else {
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("healthz = %d, want 200 without login", response.StatusCode)
		}
	}
	if got := post(t, server, "/api/GetConfig", "[]", nil).StatusCode; got != http.StatusUnauthorized {
		t.Fatalf("anonymous API = %d, want 401", got)
	}
	if got := postForm(t, server, "/login", "password=wrong").StatusCode; got != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", got)
	}

	response := postForm(t, server, "/login", "password=secret")
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("login = %d, want 303", response.StatusCode)
	}
	var session *http.Cookie
	for _, cookie := range response.Cookies() {
		if cookie.Name == "crier_session" {
			session = cookie
		}
	}
	if session == nil || !session.HttpOnly {
		t.Fatal("login must set an HttpOnly session cookie")
	}

	response = post(t, server, "/api/GetConfig", "[]", session)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("authorized API = %d, want 200", response.StatusCode)
	}
}

func TestConfigRoundTripThroughAPI(t *testing.T) {
	server, _ := newServer(t, "")
	response := post(t, server, "/api/SaveConfig",
		`[{"printer":"192.168.31.121","paper":576,"cutter":false,"beeper":true,"queueLimit":5,"setupDone":true}]`, nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("SaveConfig = %d", response.StatusCode)
	}
	response = post(t, server, "/api/GetConfig", "[]", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GetConfig = %d", response.StatusCode)
	}
	buf := make([]byte, 4096)
	n, _ := response.Body.Read(buf)
	body := string(buf[:n])
	for _, want := range []string{`"printer":"192.168.31.121"`, `"paper":576`, `"cutter":false`, `"queueLimit":5`} {
		if !strings.Contains(body, want) {
			t.Fatalf("config body missing %s: %s", want, body)
		}
	}
}

func TestUnknownEndpointIs404(t *testing.T) {
	server, _ := newServer(t, "")
	if got := post(t, server, "/api/Nope", "[]", nil).StatusCode; got != http.StatusNotFound {
		t.Fatalf("unknown endpoint = %d, want 404", got)
	}
}
