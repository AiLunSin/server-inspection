package web

import (
	"context"
	"embed"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"sip/internal/audit"
	"sip/internal/auth"
	"sip/internal/model"
	"sip/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

// RunFunc 手动巡检入口（由 main 注入 engine）。
type RunFunc func(ctx context.Context, taskID string) (string, error)

// Options Web 运行参数。
type Options struct {
	SessionTTL time.Duration
	TrustProxy bool
	Demo       bool
}

// Server SSR Web 服务。
type Server struct {
	store   *store.Store
	log     *slog.Logger
	audit   *audit.Recorder
	limiter *auth.Limiter
	tpl     *template.Template
	opts    Options
	runFunc RunFunc
	now     func() time.Time
}

// New 创建 Web 服务。
func New(st *store.Store, log *slog.Logger, opts Options, runFunc RunFunc) (*Server, error) {
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 12 * time.Hour
	}
	tpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Server{
		store:   st,
		log:     log,
		audit:   audit.New(st, log),
		limiter: auth.NewLimiter(5, time.Minute),
		tpl:     tpl,
		opts:    opts,
		runFunc: runFunc,
		now:     time.Now,
	}, nil
}

// Handler 返回路由。
func (s *Server) Handler() http.Handler { return s.routes() }

type sampleGroup struct {
	HostID  string
	Samples []model.Sample
}

type pageData struct {
	Title      string
	Page       string
	User       string
	Now        time.Time
	Demo       bool
	LoginError string
	Message    string
	Hosts      []model.Host
	Runs       []model.Run
	Run        *model.RunView
	Groups     []sampleGroup
	Alerts     []model.Alert
	HostCount  int
	Firing     int
	Healthy    int
	Warning    int
	Critical   int
	Latest     *model.Run
	HostStatus map[string]string

	Host        *model.Host
	HostHealth  model.Health
	HostSamples []model.Sample
	Trends      []trendSeries
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	data.Now = s.now()
	data.Demo = s.opts.Demo
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpl.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("render failed", "template", name, "error", err)
		http.Error(w, "页面渲染失败", http.StatusInternalServerError)
	}
}
