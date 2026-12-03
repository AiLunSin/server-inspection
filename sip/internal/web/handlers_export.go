package web

import (
	"net/http"
	"strings"

	"sip/internal/model"
	"sip/internal/report"
)

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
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
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("fmt")))
	if format == "" {
		format = "md"
	}
	var body, contentType, ext string
	switch format {
	case "md":
		body, contentType, ext = report.Markdown(view), "text/markdown; charset=utf-8", "md"
	case "html":
		body, contentType, ext = report.HTML(view), "text/html; charset=utf-8", "html"
	default:
		http.Error(w, model.CodeExportUnsupported+": 仅支持 md/html", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+view.Run.ID+"."+ext+`"`)
	_, _ = w.Write([]byte(body))
}
