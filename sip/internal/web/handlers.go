package web

import (
	"context"
	"net/http"
	"time"

	"sip/internal/auth"
	"sip/internal/model"
)

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if s.sessionUser(r) != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	s.render(w, "login.html", pageData{Title: "登录", Page: "login"})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.limiter.Allow(ip) {
		s.audit.Record(r.Context(), "", "login", "admin", "rate_limited", ip)
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, "login.html", pageData{Title: "登录", Page: "login", LoginError: "尝试过于频繁，请稍后再试"})
		return
	}
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, "login.html", pageData{Title: "登录", Page: "login", LoginError: "表单无效"})
		return
	}
	username := r.FormValue("username")
	password := r.FormValue("password")
	u, err := s.store.FindUserByUsername(r.Context(), username)
	if err != nil || u == nil || !auth.VerifyPassword(password, u.PasswordHash) {
		s.audit.Record(r.Context(), username, "login", username, "failed", ip)
		w.WriteHeader(http.StatusUnauthorized)
		s.render(w, "login.html", pageData{Title: "登录", Page: "login", LoginError: "用户名或密码错误"})
		return
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		http.Error(w, "会话语义初始化失败", http.StatusInternalServerError)
		return
	}
	expires := time.Now().Add(s.opts.SessionTTL)
	if err := s.store.CreateSession(r.Context(), model.Session{TokenHash: hash, UserID: u.ID, ExpiresAt: expires}); err != nil {
		http.Error(w, "会话写入失败", http.StatusInternalServerError)
		return
	}
	_ = s.store.TouchLogin(r.Context(), u.ID, time.Now())
	s.limiter.Reset(ip)
	s.audit.Record(r.Context(), username, "login", username, "success", ip)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		MaxAge:   int(s.opts.SessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	n, _ := s.store.HostCount(r.Context())
	firing, _ := s.store.CountAlertsByStatus(r.Context(), model.AlertFiring)
	latest, _ := s.store.LatestRun(r.Context())
	counts, _ := s.store.LatestHealthCounts(r.Context())
	s.render(w, "index.html", pageData{
		Title:     "总览",
		Page:      "index",
		User:      s.actor(r),
		HostCount: n,
		Firing:    firing,
		Healthy:   counts[model.HealthHealthy],
		Warning:   counts[model.HealthWarning],
		Critical:  counts[model.HealthCritical],
		Latest:    latest,
	})
}

func (s *Server) handleHosts(w http.ResponseWriter, r *http.Request) {
	hosts, err := s.store.ListHosts(r.Context())
	if err != nil {
		http.Error(w, "读取主机失败", http.StatusInternalServerError)
		return
	}
	latest, _ := s.store.LatestRun(r.Context())
	status := map[string]string{}
	if latest != nil {
		if view, _ := s.store.RunView(r.Context(), latest.ID); view != nil {
			for _, hr := range view.HostRuns {
				status[hr.HostID] = hr.Status
			}
		}
	}
	s.render(w, "hosts.html", pageData{Title: "主机", Page: "hosts", User: s.actor(r), Hosts: hosts, Latest: latest, HostStatus: status})
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.store.ListRuns(r.Context(), 50, 0)
	if err != nil {
		http.Error(w, "读取报告失败", http.StatusInternalServerError)
		return
	}
	s.render(w, "runs.html", pageData{Title: "报告", Page: "runs", User: s.actor(r), Runs: runs})
}

func (s *Server) handleRunDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	view, err := s.store.RunView(r.Context(), id)
	if err != nil {
		http.Error(w, "读取报告失败", http.StatusInternalServerError)
		return
	}
	if view == nil {
		http.Error(w, "报告不存在", http.StatusNotFound)
		return
	}
	groups := []sampleGroup{}
	idx := map[string]int{}
	for _, smp := range view.Samples {
		i, ok := idx[smp.HostID]
		if !ok {
			idx[smp.HostID] = len(groups)
			groups = append(groups, sampleGroup{HostID: smp.HostID, Samples: []model.Sample{smp}})
			continue
		}
		groups[i].Samples = append(groups[i].Samples, smp)
	}
	s.render(w, "run_detail.html", pageData{Title: "报告详情", Page: "runs", User: s.actor(r), Run: view, Groups: groups})
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	alerts, err := s.store.ListAlerts(r.Context(), 100)
	if err != nil {
		http.Error(w, "读取告警失败", http.StatusInternalServerError)
		return
	}
	s.render(w, "alerts.html", pageData{Title: "告警", Page: "alerts", User: s.actor(r), Alerts: alerts})
}

func (s *Server) handleAckAlert(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.AckAlert(r.Context(), id, time.Now()); err != nil {
		http.Error(w, "确认告警失败", http.StatusNotFound)
		return
	}
	s.audit.Record(r.Context(), s.actor(r), "alert_ack", id, "success", s.clientIP(r))
	http.Redirect(w, r, "/alerts", http.StatusFound)
}

func (s *Server) handleManualRun(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	if s.runFunc == nil {
		s.render(w, "runs.html", pageData{Title: "报告", Page: "runs", User: s.actor(r), Message: "演示模式不支持手动巡检"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	runID, err := s.runFunc(ctx, taskID)
	if err != nil {
		s.audit.Record(ctx, s.actor(r), "manual_run", taskID, "failed", s.clientIP(r))
		http.Error(w, "手动巡检失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit.Record(ctx, s.actor(r), "manual_run", taskID, "success", s.clientIP(r))
	http.Redirect(w, r, "/runs/"+runID, http.StatusFound)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.Ping(); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ready"))
}
