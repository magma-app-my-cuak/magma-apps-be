package docs

import "embed"

//go:embed openapi.yaml swagger/index.html swagger/initialize.js
var Files embed.FS
