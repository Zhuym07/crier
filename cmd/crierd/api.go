package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/Zhuym07/crier/internal/crier"
)

var errMissingAppScript = errors.New("index.html 里找不到 app.js 引用")

// routes wires the browser UI, the login form and the JSON API that replaces
// the Wails bindings method for method.
func routes(svc *crier.Service, password, webDir string, index []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			loginPage(w, "")
			return
		}
		if err := r.ParseForm(); err != nil {
			loginPage(w, "请求格式不正确")
			return
		}
		// Accept a trailing space difference, then compare in constant time.
		if r.Form.Get("password") != password {
			loginPage(w, "口令不正确")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "crier_session",
			Value:    sessionToken(password),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   14 * 24 * 3600,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "crier_session", Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
	mux.HandleFunc("/api/", apiHandler(svc, password))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !authenticated(r, password) {
			loginPage(w, "")
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(index)
			return
		}
		http.FileServer(http.Dir(webDir)).ServeHTTP(w, r)
	})
	return mux
}

var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="zh-Hans"><head><meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>传令 Crier</title>
<style>
 body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f2ee;
      font:15px/1.6 "Microsoft YaHei","Noto Sans CJK SC",sans-serif;color:#2b2b2b}
 form{background:#fff;padding:32px;border-radius:14px;box-shadow:0 8px 30px rgba(0,0,0,.08);width:300px}
 h1{margin:0 0 4px;font-size:20px}
 p{margin:0 0 20px;color:#6b6b6b;font-size:13px}
 input{width:100%;box-sizing:border-box;padding:10px 12px;border:1px solid #d9d4cc;border-radius:8px;font-size:15px}
 button{margin-top:14px;width:100%;padding:11px;border:0;border-radius:8px;background:#b4472f;color:#fff;font-size:15px;cursor:pointer}
 .err{margin-top:12px;color:#b4472f;font-size:13px}
</style></head><body>
<form method="post" action="/login">
 <h1>传令 Crier</h1>
 <p>请输入配置里的访问口令。</p>
 <input type="password" name="password" autofocus autocomplete="current-password" aria-label="访问口令" />
 <button type="submit">进入</button>
 {{if .Error}}<div class="err">{{.Error}}</div>{{end}}
</form></body></html>`))

func loginPage(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = loginTemplate.Execute(w, struct{ Error string }{message})
}

// apiHandler maps /api/<Method> to the same call the desktop bindings make.
func apiHandler(svc *crier.Service, password string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		if !authenticated(r, password) {
			writeError(w, http.StatusUnauthorized, "需要登录")
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/api/")
		handler, ok := apiRoutes[name]
		if !ok {
			writeError(w, http.StatusNotFound, "没有这个接口: "+name)
			return
		}
		var args []json.RawMessage
		if data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil && len(data) > 0 {
			if err := json.Unmarshal(data, &args); err != nil {
				writeError(w, http.StatusBadRequest, "参数格式不正确")
				return
			}
		}
		result, err := handler(svc, r.Context(), args)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(w).Encode(result); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

type apiFunc func(svc *crier.Service, ctx context.Context, args []json.RawMessage) (any, error)

// arg decodes one positional argument, mirroring how Wails passes them.
func arg[T any](args []json.RawMessage, index int) (T, error) {
	var value T
	if index >= len(args) {
		return value, fmt.Errorf("缺少第 %d 个参数", index+1)
	}
	if err := json.Unmarshal(args[index], &value); err != nil {
		return value, fmt.Errorf("第 %d 个参数格式不正确: %w", index+1, err)
	}
	return value, nil
}

func noArgs(fn func(*crier.Service) (any, error)) apiFunc {
	return func(svc *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		return fn(svc)
	}
}

var errServerUpdate = errors.New("容器/服务模式请更新镜像：docker compose pull && docker compose up -d")

var apiRoutes = map[string]apiFunc{
	"GetConfig":             noArgs(func(s *crier.Service) (any, error) { return s.Config(), nil }),
	"GetLastError":          noArgs(func(s *crier.Service) (any, error) { return s.LastError(), nil }),
	"ListPrinters":          noArgs(func(s *crier.Service) (any, error) { return s.Printers() }),
	"History":               noArgs(func(s *crier.Service) (any, error) { return s.History(), nil }),
	"CheckNow":              noArgs(func(s *crier.Service) (any, error) { return nil, s.CheckNow() }),
	"PreviewDataURL":        noArgs(func(s *crier.Service) (any, error) { return s.TestPreview() }),
	"ListPlugins":           noArgs(func(s *crier.Service) (any, error) { return s.ListPlugins() }),
	"CurrentVersion":        noArgs(func(s *crier.Service) (any, error) { return s.CurrentVersion(), nil }),
	"PluginReleaseURL":      noArgs(func(*crier.Service) (any, error) { return crier.OfficialPluginReleaseURL, nil }),
	"OpenPluginReleasePage": noArgs(func(*crier.Service) (any, error) { return crier.OfficialPluginReleaseURL, nil }),
	"OpenReleasesPage":      noArgs(func(*crier.Service) (any, error) { return crier.ReleasesPage, nil }),

	"SaveConfig": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		cfg, err := arg[crier.Config](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.Save(cfg)
	},
	"TestPrint": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		printer, err := arg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.TestPrint(printer)
	},
	"TestEmail": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		cfg, err := arg[crier.EmailConfig](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.TestEmail(cfg)
	},
	"TestAI": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		cfg, err := arg[crier.AIConfig](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.TestAI(cfg)
	},
	"Acknowledge": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		id, err := arg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.Acknowledge(id)
	},
	"SavePlugin": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		spec, err := arg[crier.PluginSpec](args, 0)
		if err != nil {
			return nil, err
		}
		return s.SavePlugin(spec)
	},
	"SetPluginEnabled": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		id, err := arg[string](args, 0)
		if err != nil {
			return nil, err
		}
		enabled, err := arg[bool](args, 1)
		if err != nil {
			return nil, err
		}
		return nil, s.SetPluginEnabled(id, enabled)
	},
	"RemovePlugin": func(s *crier.Service, _ context.Context, args []json.RawMessage) (any, error) {
		id, err := arg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, s.RemovePlugin(id)
	},
	"CheckUpdate": func(s *crier.Service, ctx context.Context, _ []json.RawMessage) (any, error) {
		return s.CheckUpdate(ctx), nil
	},
	// The desktop build downloads and runs an installer; a server is upgraded by
	// replacing its image, so these two explain that instead of pretending.
	"DownloadUpdate": func(*crier.Service, context.Context, []json.RawMessage) (any, error) {
		return nil, errServerUpdate
	},
	"InstallUpdate": func(*crier.Service, context.Context, []json.RawMessage) (any, error) {
		return nil, errServerUpdate
	},
	"PickPluginExecutable": func(*crier.Service, context.Context, []json.RawMessage) (any, error) {
		return nil, errors.New("服务模式没有文件选择框，请直接填写插件可执行文件在容器内的路径")
	},
}
