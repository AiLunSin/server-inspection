package web

import (
	"net/http"
	"time"

	"sip/internal/model"
)

func (s *Server) handleHostDetail(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	hosts, err := s.store.ListHosts(r.Context())
	if err != nil {
		http.Error(w, "读取主机失败", http.StatusInternalServerError)
		return
	}
	var host *model.Host
	for i := range hosts {
		if hosts[i].Name == name {
			host = &hosts[i]
			break
		}
	}
	if host == nil {
		http.Error(w, "主机不存在", http.StatusNotFound)
		return
	}

	latest, _ := s.store.LatestRun(r.Context())
	hostHealth := model.HealthUnknown
	var samples []model.Sample
	if latest != nil {
		if view, err := s.store.RunView(r.Context(), latest.ID); err == nil && view != nil {
			for _, smp := range view.Samples {
				if smp.HostID == name {
					samples = append(samples, smp)
				}
			}
			for _, hr := range view.HostRuns {
				if hr.HostID == name {
					hostHealth = hr.Health
				}
			}
		}
	}
	metrics, _ := s.store.ListMetricHourly(r.Context(), name, s.now().Add(-7*24*time.Hour), 500)

	s.render(w, "host_detail.html", pageData{
		Title:       "主机 " + name,
		Page:        "hosts",
		User:        s.actor(r),
		Host:        host,
		HostHealth:  hostHealth,
		HostSamples: samples,
		Latest:      latest,
		Trends:      buildTrends(metrics),
	})
}
