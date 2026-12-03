package model

import "time"

// Run 一次巡检（报告 = runs + samples 视图，技术方案 §6.2）。
type Run struct {
	ID         string     `json:"id"`
	TaskID     string     `json:"task_id"`
	Trigger    Trigger    `json:"trigger"`
	PlannedAt  time.Time  `json:"planned_at"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Status     RunStatus  `json:"status"`
	Overall    Health     `json:"overall"`
	HostTotal  int        `json:"host_total"`
	HostOK     int        `json:"host_ok"`
	HostFail   int        `json:"host_fail"`
}

// HostRun 一次巡检中单台主机的执行结果。
type HostRun struct {
	RunID      string `json:"run_id"`
	HostID     string `json:"host_id"`
	Status     string `json:"status"`
	Health     Health `json:"health"`
	ErrorCode  string `json:"error_code,omitempty"`
	ErrorMsg   string `json:"error_msg,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// RunView 报告视图。
type RunView struct {
	Run      Run
	HostRuns []HostRun
	Samples  []Sample
}
