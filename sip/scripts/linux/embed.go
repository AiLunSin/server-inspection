package linuxscripts

import _ "embed"

// CollectTemplate 是内嵌到二进制的只读采集脚本模板（技术方案 §5.2）。
//
//go:embed collect.sh.tmpl
var CollectTemplate string
