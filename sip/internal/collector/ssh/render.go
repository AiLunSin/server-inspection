package ssh

import (
	"fmt"
	"strings"
	"text/template"
	"time"

	linuxscripts "sip/scripts/linux"

	"sip/internal/model"
)

type renderData struct {
	CPU bool
	Mem bool
	Gap string
}

// RenderLinux 按 want 渲染采集脚本：未配置项不生成 section（spec 5.1.5）。
func RenderLinux(want []model.ItemKey, gap time.Duration) (string, error) {
	set := map[model.ItemKey]bool{}
	for _, k := range want {
		set[k] = true
	}
	data := renderData{
		CPU: set[model.ItemCPUUsage],
		Mem: set[model.ItemMemUsage] || set[model.ItemSwapUsage],
		Gap: formatGap(gap),
	}
	tmpl, err := template.New("collect").Parse(linuxscripts.CollectTemplate)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", err
	}
	// 模板文件若被 Windows 编辑器/git autocrlf 改成 CRLF，远端 `sh -s` 会因
	// `fi\r`、`then\r` 直接语法错误，这里统一抹掉 CR（见 .gitattributes）。
	return strings.ReplaceAll(b.String(), "\r\n", "\n"), nil
}

func formatGap(d time.Duration) string {
	if d <= 0 {
		return "0.5"
	}
	secs := d.Seconds()
	return fmt.Sprintf("%.2f", secs)
}
