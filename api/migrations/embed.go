// Package migrations embeds the goose migration files so the binary can apply them.
package migrations

import "embed"

// FS holds every migration file.
//
//go:embed *.sql
var FS embed.FS
