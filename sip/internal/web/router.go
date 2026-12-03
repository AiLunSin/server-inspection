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
	mux.HandleFunc("GET /runs", s.requireAuth(s.handleRuns))
	mux.HandleFunc("GET /runs/{id}", s.requireAuth(s.handleRunDetail))
	mux.HandleFunc("GET /alerts", s.requireAuth(s.handleAlerts))
	mux.HandleFunc("POST /alerts/{id}/ack", s.requireAuth(s.handleAckAlert))
	mux.HandleFunc("POST /tasks/{id}/run", s.requireAuth(s.handleManualRun))

	return mux
}
