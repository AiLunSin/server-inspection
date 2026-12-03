package web

import (
	"net"
	"net/http"
	"strings"
	"time"

	"sip/internal/auth"
	"sip/internal/model"
)

const sessionCookie = "sip_session"

func (s *Server) clientIP(r *http.Request) string {
	if s.opts.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

type sessionUser struct {
	User  *model.User
	Token string
}

func (s *Server) sessionUser(r *http.Request) *sessionUser {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	sess, err := s.store.GetSession(r.Context(), auth.HashToken(c.Value))
	if err != nil || sess == nil {
		return nil
	}
	if time.Now().After(sess.ExpiresAt) {
		_ = s.store.DeleteSession(r.Context(), sess.TokenHash)
		return nil
	}
	u, err := s.store.GetUserByID(r.Context(), sess.UserID)
	if err != nil || u == nil {
		return nil
	}
	return &sessionUser{User: u, Token: c.Value}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.sessionUser(r) == nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next(w, r)
	}
}

func (s *Server) actor(r *http.Request) string {
	if su := s.sessionUser(r); su != nil {
		return su.User.Username
	}
	return ""
}
