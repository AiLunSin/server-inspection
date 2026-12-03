package ssh

import (
	"fmt"
	"strings"
	"text/template"
	"time"

	linuxscripts "sip/scripts/linux"
	winscripts "sip/scripts/windows"

	"sip/internal/model"
)

type renderData struct {
	SysInfo   bool
	Load      bool
	CPU       bool
	Mem       bool
	Disk      bool
	DiskInode bool
	DiskIO    bool
	ProcCount bool
	NeedSleep bool
	Gap       string
	Services  []string
	Processes []string
}

// RenderLinux 按 want 渲染采集脚本：未配置项不生成 section（spec 5.1.5）。
func RenderLinux(want []model.ItemKey, services, processes []string, gap time.Duration) (string, error) {
	set := map[model.ItemKey]bool{}
	for _, k := range want {
		set[k] = true
	}
	data := renderData{
		SysInfo:   set[model.ItemSysInfo],
		Load:      set[model.ItemCPULoad],
		CPU:       set[model.ItemCPUUsage],
		Mem:       set[model.ItemMemUsage] || set[model.ItemSwapUsage],
		Disk:      set[model.ItemDiskUsage],
		DiskInode: set[model.ItemDiskInode],
		DiskIO:    set[model.ItemDiskIO],
		ProcCount: set[model.ItemProcCount],
		Gap:       formatGap(gap),
		Services:  append([]string(nil), services...),
		Processes: append([]string(nil), processes...),
	}
	data.NeedSleep = data.CPU || data.DiskIO

	script, err := execTemplate("linux-collect", linuxscripts.CollectTemplate, data)
	if err != nil {
		return "", err
	}
	// 模板文件若被 Windows 编辑器/git autocrlf 改成 CRLF，远端 `sh -s` 会因
	// `fi\r`、`then\r` 直接语法错误，这里统一抹掉 CR（见 .gitattributes）。
	return strings.ReplaceAll(script, "\r\n", "\n"), nil
}

type winRenderData struct {
	CPU       bool
	Mem       bool
	ProcCount bool
	Disk      bool
	Svc       bool
	CPUGapMS  int
	DiskList  string
	SvcList   string
}

// RenderWindows 按 want 渲染 PowerShell 采集脚本（输出单个 JSON）。
func RenderWindows(want []model.ItemKey, disks, services []string, gap time.Duration) (string, error) {
	set := map[model.ItemKey]bool{}
	for _, k := range want {
		set[k] = true
	}
	gapMS := int(gap / time.Millisecond)
	if gapMS <= 0 {
		gapMS = 500
	}
	data := winRenderData{
		CPU:       set[model.ItemCPUUsage],
		Mem:       set[model.ItemMemUsage] || set[model.ItemSwapUsage],
		ProcCount: set[model.ItemProcCount],
		Disk:      set[model.ItemDiskUsage] || set[model.ItemDiskInode],
		Svc:       set[model.ItemServiceState],
		CPUGapMS:  gapMS,
		DiskList:  psStringList(disks),
		SvcList:   psStringList(services),
	}
	script, err := execTemplate("windows-collect", winscripts.CollectTemplate, data)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(script, "\r\n", "\n"), nil
}

func execTemplate(name, body string, data any) (string, error) {
	tmpl, err := template.New(name).Parse(body)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// psStringList 把配置值渲染为 PowerShell 单引号字符串数组；配置已过白名单正则，
// 这里仍做单引号转义作为纵深防御。
func psStringList(items []string) string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		out = append(out, "'"+strings.ReplaceAll(s, "'", "''")+"'")
	}
	return strings.Join(out, ",")
}

func formatGap(d time.Duration) string {
	if d <= 0 {
		return "0.5"
	}
	secs := d.Seconds()
	return fmt.Sprintf("%.2f", secs)
}
