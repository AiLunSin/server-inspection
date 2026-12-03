package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	"sip/internal/auth"
	sshcollector "sip/internal/collector/ssh"
	"sip/internal/config"
	"sip/internal/engine"
	"sip/internal/logging"
	"sip/internal/model"
	"sip/internal/store"
	"sip/internal/web"
)

var version = "0.1.0"

func main() { os.Exit(run()) }

func run() int {
	var (
		configPath  string
		listen      string
		demo        bool
		showVersion bool
	)
	flag.StringVar(&configPath, "config", "./config.yaml", "配置文件路径")
	flag.StringVar(&listen, "listen", "", "HTTP 监听地址（覆盖配置，如 :8080）")
	flag.BoolVar(&demo, "demo", false, "演示模式：内置示例数据，无需真实主机")
	flag.BoolVar(&showVersion, "version", false, "打印版本")
	flag.Parse()

	if showVersion {
		fmt.Printf("sip %s\n", version)
		return 0
	}
	if demo {
		if err := runDemo(listen); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	if err := runServer(configPath, listen); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runDemo(listen string) error {
	log := logging.New("info", "demo", os.Stdout)
	dir, err := os.MkdirTemp("", "sip-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	st, err := store.Open(filepath.Join(dir, "sip.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx := context.Background()
	if err := st.SeedDemo(ctx); err != nil {
		return err
	}
	password := os.Getenv("SIP_DEMO_PASSWORD")
	if password == "" {
		password = "demo"
	}
	if err := ensureAdmin(st, "admin", password); err != nil {
		return err
	}
	if listen == "" {
		listen = ":8080"
	}
	srv, err := web.New(st, log, web.Options{SessionTTL: 12 * time.Hour, Demo: true}, nil)
	if err != nil {
		return err
	}
	fmt.Printf("SIP 演示模式已启动: http://127.0.0.1%s\n账号: admin\n密码: %s\n", listen, password)
	return serve(ctx, listen, srv.Handler(), log)
}

func runServer(configPath, listen string) error {
	loaded, err := config.Load(configPath)
	if err != nil {
		return err
	}
	cfg := loaded.Config
	log := logging.New(cfg.Logging.Level, "sip", os.Stdout)
	log.Info("config loaded", "path", configPath, "hosts", len(cfg.Hosts), "tasks", len(cfg.Tasks))

	st, err := store.Open(cfg.Storage.Path)
	if err != nil {
		return err
	}
	defer st.Close()

	ctx := context.Background()
	if n, err := st.MarkInterrupted(ctx); err == nil && n > 0 {
		log.Warn("marked interrupted runs", "count", n)
	}
	if err := st.UpsertHosts(ctx, cfg.Hosts); err != nil {
		return err
	}
	if err := st.UpsertTasks(ctx, cfg.Tasks, cfg.Items); err != nil {
		return err
	}
	_ = st.AppendAudit(ctx, model.AuditEntry{
		At: time.Now(), Actor: "system", Action: "config_load", Target: configPath, Result: "success",
	})

	adminPassword := os.Getenv("SIP_ADMIN_PASSWORD")
	if adminPassword == "" {
		adminPassword, err = auth.NewRandomPassword()
		if err != nil {
			return err
		}
	}
	if err := ensureAdmin(st, "admin", adminPassword); err != nil {
		return err
	}

	known, _ := st.ListHostKeys(ctx)
	policy := sshcollector.HostKeyPolicy{
		KnownHostsPath: cfg.Collect.SSH.KnownHosts,
		Insecure:       cfg.Collect.SSH.InsecureIgnoreHostKey,
		Known:          known,
		Remember: func(hostID, keyType, fingerprint string) error {
			return st.UpsertHostKey(context.Background(), model.HostKey{
				HostID: hostID, KeyType: keyType, Fingerprint: fingerprint, FirstSeenAt: time.Now(),
			})
		},
	}
	col := sshcollector.New(cfg.Collect, policy)

	parsers := analyze.NewRegistry()
	parsers.Register(linux.NewParser())

	eng := engine.New(st, loaded, parsers, col, log)
	runFunc := func(ctx context.Context, taskID string) (string, error) {
		return eng.Run(ctx, taskID, model.TriggerManual, time.Now())
	}

	if listen == "" {
		listen = cfg.Server.Listen
	}
	srv, err := web.New(st, log, web.Options{
		SessionTTL: cfg.Auth.SessionTTL.D(),
		TrustProxy: cfg.Server.TrustProxy,
	}, runFunc)
	if err != nil {
		return err
	}
	fmt.Printf("SIP 已启动: http://127.0.0.1%s\n", listen)
	return serve(ctx, listen, srv.Handler(), log)
}

func ensureAdmin(st *store.Store, username, password string) error {
	ctx := context.Background()
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u := model.User{
		ID: model.NewULID(), Username: username, PasswordHash: hash, Role: "admin", CreatedAt: time.Now(),
	}
	if err := st.CreateUser(ctx, u); err != nil {
		return err
	}
	fmt.Printf("初始管理员账号: %s\n初始密码: %s\n", username, password)
	return nil
}

func serve(ctx context.Context, addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		if strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "Only one usage of each socket address") {
			return fmt.Errorf("%s: %v", model.CodePortInUse, err)
		}
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
