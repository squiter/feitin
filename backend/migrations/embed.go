package migrations

import "embed"

// Files holds all forward-only SQL migrations in execution order.
//
//go:embed *.sql
var Files embed.FS
