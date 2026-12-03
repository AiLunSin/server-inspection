package web

import "net/http"

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)

	mux.HandleFunc("GET /", s.requireAuth(s.handleIndex))
	mux.HandleFunc("GET /hosts", s.requireAuth(s.handleHosts))
	mux.HandleFunc("GET /hosts/{name}", s.requireAuth(s.handleHostDetail))
	mux.HandleFunc("GET /runs", s.requireAuth(s.handleRuns))
	mux.HandleFunc("GET /runs/{id}", s.requireAuth(s.handleRunDetail))
	mux.HandleFunc("GET /runs/{id}/export", s.requireAuth(s.handleExport))
	mux.HandleFunc("GET /alerts", s.requireAuth(s.handleAlerts))
	mux.HandleFunc("POST /alerts/{id}/ack", s.requireAuth(s.handleAckAlert))
	mux.HandleFunc("POST /tasks/{id}/run", s.requireAuth(s.handleManualRun))

	mux.HandleFunc("GET /api/v1/hosts", s.requireAPIAuth(s.apiHosts))
	mux.HandleFunc("GET /api/v1/runs", s.requireAPIAuth(s.apiRuns))
	mux.HandleFunc("GET /api/v1/runs/{id}", s.requireAPIAuth(s.apiRunDetail))
	mux.HandleFunc("GET /api/v1/alerts", s.requireAPIAuth(s.apiAlerts))

	return mux
}
