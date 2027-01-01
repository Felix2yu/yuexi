package main

import (
	"log"
	"net/http"
	"os"
	"time"
	"yuexi/internal/db"
	"yuexi/internal/handler"
	"yuexi/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// buildRouter constructs the application HTTP router with all routes registered.
func buildRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Compress(5))
	r.Use(slowRequestLogger)
	r.Use(middleware.Recoverer)

	// /healthz 是跨仓库统一探活入口（见 .github/docs/api-contract.md），/health 保留为别名。
	r.Get("/healthz", handler.Health)
	r.Get("/health", handler.Health)

	// Auth routes (no middleware)
	r.Get("/login", handler.LoginPage)
	r.Post("/login", handler.LoginPost)
	r.Get("/register", handler.RegisterPage)
	r.Post("/register", handler.RegisterPost)
	r.Post("/logout", handler.LogoutPost)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(handler.AuthMiddleware)

		r.Get("/", handler.Home)
		r.Get("/person", handler.PersonList)
		r.Get("/person/edit", handler.PersonEdit)

		r.Get("/settings", handler.Settings)

		r.Get("/settings/password", handler.PasswordPage)
		r.Post("/settings/password", handler.PasswordPost)

		r.Get("/api/records", handler.RecordAPI)
		r.Post("/api/records", handler.RecordCreateAPI)
		r.Put("/api/records/{id}", handler.RecordWriteAPI)
		r.Delete("/api/records/{id}", handler.RecordWriteAPI)

		// JSON 写接口：原生客户端使用，避免表单 + 303。
		r.Post("/api/persons", handler.PersonCreateAPI)
		r.Put("/api/persons/{id}", handler.PersonWriteAPI)
		r.Delete("/api/persons/{id}", handler.PersonWriteAPI)

		r.Get("/export", handler.ExportPage)
		r.Get("/export/download", handler.ExportDownload)
		r.Post("/import", handler.ImportHandler)

		r.Get("/api/notification", handler.NotificationConfigAPI)
		r.Post("/api/notification", handler.NotificationConfigAPI)
		r.Post("/api/notification/test", handler.NotificationTest)
		r.Get("/api/notification/status", handler.NotificationStatus)
		r.Get("/api/anomaly", handler.CycleAnomalyAPI)

		r.Get("/stats", handler.StatsPage)
		r.Get("/api/stats", handler.StatsAPI)

		r.Route("/api/daily", func(r chi.Router) {
			r.Get("/", handler.DailyLogAPI)
			r.Post("/", handler.DailyLogAPI)
			r.Delete("/", handler.DailyLogAPI)
		})
	})

	// PWA static files (no auth)
	r.Get("/static/*", handler.ServeStatic)
	r.Get("/manifest.json", handler.ServeManifest)
	r.Get("/sw.js", handler.ServeSW)
	r.Get("/icon-192.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeIcon(w, r, 192) })
	r.Get("/icon-512.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeIcon(w, r, 512) })
	r.Get("/icon-maskable-192.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeMaskableIcon(w, r, 192) })
	r.Get("/icon-maskable-512.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeMaskableIcon(w, r, 512) })
	// apple-touch 用满幅出血版本（iOS 自己切圆角，带透明角会显示成黑角）
	r.Get("/apple-touch-icon.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeMaskableIcon(w, r, 180) })
	r.Get("/favicon.ico", handler.ServeFavicon)
	r.Get("/favicon.svg", handler.ServeFaviconSVG)
	r.Get("/favicon.png", func(w http.ResponseWriter, r *http.Request) { handler.ServeIcon(w, r, 32) })

	return r
}

// slowRequestLogger records only requests that are slow (>200ms) or returned a
// server error. This keeps per-request log volume low under load; the nginx
// reverse proxy already writes a full access log at the edge.
func slowRequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if d := time.Since(start); d >= 200*time.Millisecond || sw.status >= 500 {
			log.Printf("[slow] %s %s %d %s", r.Method, r.URL.Path, sw.status, d)
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// dbPathFromEnv 返回 SQLite 数据文件路径，主进程与 backup 子命令共用。
func dbPathFromEnv() string {
	if p := os.Getenv("YUEXI_DB_PATH"); p != "" {
		return p
	}
	return "data/yuexi.db"
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "backup":
			// 外部备份工具（docker-db-auto-backup 等）经 docker exec 调用 `yuexi backup`，
			// 把一致性快照写到 stdout。必须在这里拦截、早于一切初始化：导出进程不建目录、
			// 不跑迁移、不起后台任务，只做这一件事。
			if err := runBackup(os.Stdout); err != nil {
				log.Fatalf("备份导出失败: %v", err)
			}
			return
		case "reset-password":
			if err := runResetPassword(os.Args[2:], os.Stdin, os.Stdout); err != nil {
				log.Fatal(err)
			}
			return
		case "list-users":
			if err := runListUsers(os.Stdout); err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	dbPath := dbPathFromEnv()

	db.Init(dbPath)
	defer db.Close()

	port := "8080"
	if p := os.Getenv("YUEXI_PORT"); p != "" {
		port = p
	}

	r := buildRouter()

	// Start notification checker
	service.StartNotificationChecker()
	defer service.StopNotificationChecker()

	log.Printf("月汐启动在 http://localhost:%s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatal(err)
	}
}
