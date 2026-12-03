package windows

import _ "embed"

// CollectTemplate 是内嵌到二进制的 Windows 采集脚本模板（design §5.4）。
//
//go:embed collect.ps1.tmpl
var CollectTemplate string
