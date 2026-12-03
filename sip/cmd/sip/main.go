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

	"sip/internal/alert"
	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	"sip/internal/analyze/windows"
	"sip/internal/auth"
	sshcollector "sip/internal/collector/ssh"
	"sip/internal/config"
	"sip/internal/engine"
	"sip/internal/logging"
	"sip/internal/model"
	"sip/internal/notify"
	notifysmtp "sip/internal/notify/smtp"
	notifywebhook "sip/internal/notify/webhook"
	"sip/internal/scheduler"
	"sip/internal/store"
	"sip/internal/web"
)

var version = "0.1.0"

func main() { os.Exit(run()) }

func run() int {
	if len(os.Args) > 1 && os.Args[1] == "notify" {
		return runNotify(os.Args[2:])
	}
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

// runNotify 实现 `sip notify <action>`，目前仅支持 test。
func runNotify(args []string) int {
	if len(args) == 0 || args[0] != "test" {
		fmt.Fprintln(os.Stderr, "用法: sip notify test [--config ./config.yaml]")
		return 2
	}
	fs := flag.NewFlagSet("notify test", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "./config.yaml", "配置文件路径")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	return notifyTest(*configPath)
}

// notifyTest 用一条合成通知验证通知渠道：不启动调度、不写数据库、不跑巡检。
func notifyTest(configPath string) int {
	loaded, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cfg := loaded.Config.Notify
	channels := buildChannels(cfg)
	if len(channels) == 0 {
		fmt.Fprintln(os.Stderr, "未配置通知渠道：请设置 notify.webhook.url 或 notify.smtp.host/to")
		return 1
	}
	if cfg.Webhook != nil && cfg.Webhook.Secret == "" {
		fmt.Fprintln(os.Stderr, "提示: notify.webhook.secret 为空，将不发送 X-Sip-Signature 签名")
	}
	if cfg.SMTP != nil && cfg.SMTP.Username != "" && cfg.SMTP.Password == "" {
		fmt.Fprintln(os.Stderr, "提示: notify.smtp.password 为空，请检查 password_env 指向的环境变量是否已注入")
	}

	msg := notify.NewMessage("test", "alert-test", "task-test", "sip-test", "cpu.usage", "",
		"test", "warning", "test", notify.Float(88.8), "warning>=70", time.Now())
	ctx := context.Background()
	failed := 0
	for _, ch := range channels {
		start := time.Now()
		err := ch.Send(ctx, msg)
		cost := time.Since(start).Round(time.Millisecond)
		if err != nil {
			failed++
			fmt.Printf("[FAIL] %s (%s): %s\n", ch.Name(), cost, logging.RedactString(err.Error()))
			continue
		}
		fmt.Printf("[ OK ] %s (%s)\n", ch.Name(), cost)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func runDemo(listen string) error {
	log := logging.New("info", "demo", os.Stdout)
	// 清理上次异常终止残留的演示目录（进程被强杀时 defer 不会执行）。
	if stale, err := filepath.Glob(".sip-demo-*"); err == nil {
		for _, d := range stale {
			_ = os.RemoveAll(d)
		}
	}
	dir, err := os.MkdirTemp(".", ".sip-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	st, err := store.Open(filepath.Join(dir, "sip.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
	addr := listen
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	fmt.Printf("SIP 演示模式已启动: http://%s\n账号: admin\n密码: %s\n", addr, password)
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if n, err := st.MarkInterrupted(ctx); err == nil && n > 0 {
		log.Warn("marked interrupted runs", "count", n)
	}
	if err := st.UpsertHosts(ctx, cfg.Hosts); err != nil {
		return err
	}
	if err := st.UpsertTasks(ctx, cfg.Tasks, cfg.Items); err != nil {
		return err
	}
	// 启动对账：任务目标里已删除的主机，其历史告警不能永久悬挂。
	for _, t := range cfg.Tasks {
		targets := loaded.TargetHosts(t)
		ids := make([]string, 0, len(targets))
		for _, h := range targets {
			ids = append(ids, h.ID())
		}
		if n, err := st.ResolveAlertsForTaskExceptHosts(ctx, t.ID, ids, time.Now()); err == nil && n > 0 {
			log.Warn("resolved alerts for removed hosts", "task", t.ID, "count", n)
		}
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
	parsers.Register(windows.NewParser())

	eng := engine.New(st, loaded, parsers, col, log)
	runFunc := func(ctx context.Context, taskID string) (string, error) {
		return eng.Run(ctx, taskID, model.TriggerManual, time.Now())
	}

	channels := buildChannels(cfg.Notify)
	var sink alert.Sink
	if len(channels) > 0 {
		disp := notify.NewDispatcher(channels, 256, 2, cfg.Collect.Retry.Max, toDurations(cfg.Collect.Retry.Backoff),
			func(alertID string, err error) {
				if err != nil {
					_ = st.SetAlertNotifyError(context.Background(), alertID, logging.RedactString(err.Error()))
					return
				}
				_ = st.MarkAlertNotified(context.Background(), alertID, time.Now())
			}, log)
		disp.Start(ctx)
		defer func() {
			stop()
			disp.Wait()
		}()
		sink = disp
	}
	eng.SetAlertEvaluator(alert.New(st, sink, cfg.Notify.SuppressWindow.D(), cfg.Notify.RepeatInterval.D(), log))

	mgr := scheduler.New(eng, cfg.Tasks, log, func(e scheduler.Event) {
		_ = st.AppendAudit(context.Background(), model.AuditEntry{
			At: e.At, Actor: "scheduler", Action: "task_" + e.Kind, Target: e.TaskID, Result: e.Kind,
		})
	})
	if err := mgr.Start(ctx); err != nil {
		return err
	}
	defer mgr.Stop()

	maint := scheduler.NewMaintenance(st, cfg.Storage.Retention.DetailDays, cfg.Storage.Retention.RollupDays, log)
	maint.Start(ctx)
	defer maint.Stop()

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

func buildChannels(n model.NotifyConfig) []notify.Channel {
	var out []notify.Channel
	if n.Webhook != nil && n.Webhook.URL != "" {
		out = append(out, notifywebhook.New(n.Webhook.URL, n.Webhook.Secret, n.Webhook.Headers))
	}
	if n.SMTP != nil && n.SMTP.Host != "" && len(n.SMTP.To) > 0 {
		out = append(out, &notifysmtp.Mailer{
			Host: n.SMTP.Host, Port: n.SMTP.Port, StartTLS: n.SMTP.StartTLS,
			Username: n.SMTP.Username, Password: n.SMTP.Password,
			From: n.SMTP.From, To: n.SMTP.To,
		})
	}
	return out
}

func toDurations(in []model.Duration) []time.Duration {
	out := make([]time.Duration, 0, len(in))
	for _, d := range in {
		out = append(out, d.D())
	}
	return out
}

func serve(ctx context.Context, addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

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
