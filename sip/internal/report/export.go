package report

import (
	"fmt"
	"html"
	"strings"

	"sip/internal/model"
)

// Markdown 导出一份报告为 Markdown。
func Markdown(v *model.RunView) string {
	var b strings.Builder
	b.WriteString("# 巡检报告 " + v.Run.ID + "\n\n")
	fmt.Fprintf(&b, "- 任务：%s\n- 触发：%s\n- 计划时间：%s\n- 总体评级：%s\n- 主机：成功 %d / 失败 %d / 共 %d\n\n",
		v.Run.TaskID, v.Run.Trigger, v.Run.PlannedAt.Format("2006-01-02 15:04:05"),
		v.Run.Overall, v.Run.HostOK, v.Run.HostFail, v.Run.HostTotal)
	b.WriteString("## 主机结果\n\n")
	b.WriteString("| 主机 | 状态 | 健康 | 错误码 | 耗时(ms) |\n|---|---|---|---|---|\n")
	for _, hr := range v.HostRuns {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %d |\n", hr.HostID, hr.Status, hr.Health, hr.ErrorCode, hr.DurationMS)
	}
	b.WriteString("\n## 采集明细\n\n")
	b.WriteString("| 主机 | 采集项 | 实例 | 值 | 单位 | 状态 |\n|---|---|---|---|---|---|\n")
	for _, s := range v.Samples {
		fmt.Fprintf(&b, "| %s | %s | %s | %.2f | %s | %s |\n", s.HostID, s.Key, s.Instance, s.Value, s.Unit, s.Status)
	}
	return b.String()
}

// HTML 导出自包含 HTML（可直接浏览器打开/打印为 PDF）。
func HTML(v *model.RunView) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>巡检报告 " + html.EscapeString(v.Run.ID) + "</title>")
	b.WriteString("<style>body{font-family:-apple-system,'Segoe UI','Microsoft YaHei',sans-serif;margin:32px;color:#222}" +
		"table{border-collapse:collapse;width:100%;margin:12px 0}th,td{border:1px solid #ccc;padding:6px 8px;font-size:13px;text-align:left}" +
		"th{background:#f3f6fa}.critical{color:#c62828}.warning{color:#b26a00}.healthy{color:#2e7d32}</style></head><body>")
	b.WriteString("<h1>巡检报告 " + html.EscapeString(v.Run.ID) + "</h1><ul>")
	fmt.Fprintf(&b, "<li>任务：%s</li><li>触发：%s</li><li>计划时间：%s</li><li>总体评级：<b>%s</b></li><li>主机：成功 %d / 失败 %d / 共 %d</li></ul>",
		html.EscapeString(v.Run.TaskID), html.EscapeString(string(v.Run.Trigger)),
		v.Run.PlannedAt.Format("2006-01-02 15:04:05"), html.EscapeString(string(v.Run.Overall)),
		v.Run.HostOK, v.Run.HostFail, v.Run.HostTotal)
	b.WriteString("<h2>主机结果</h2><table><tr><th>主机</th><th>状态</th><th>健康</th><th>错误码</th><th>耗时(ms)</th></tr>")
	for _, hr := range v.HostRuns {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td></tr>",
			html.EscapeString(hr.HostID), html.EscapeString(hr.Status), html.EscapeString(string(hr.Health)),
			html.EscapeString(hr.ErrorCode), hr.DurationMS)
	}
	b.WriteString("</table><h2>采集明细</h2><table><tr><th>主机</th><th>采集项</th><th>实例</th><th>值</th><th>单位</th><th>状态</th></tr>")
	for _, s := range v.Samples {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%.2f</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(s.HostID), html.EscapeString(string(s.Key)), html.EscapeString(s.Instance),
			s.Value, html.EscapeString(s.Unit), html.EscapeString(string(s.Status)))
	}
	b.WriteString("</table></body></html>")
	return b.String()
}
