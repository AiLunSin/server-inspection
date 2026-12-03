package examples

import _ "embed"

// ConfigYAML 是内嵌的示例配置，供首启引导与文档使用。
//
//go:embed config.yaml
var ConfigYAML []byte
