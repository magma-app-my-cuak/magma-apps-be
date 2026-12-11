package database

import "embed"

//go:embed migrations/*.sql seed/demo.sql
var Files embed.FS
