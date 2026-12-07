package migrations

import "embed"

// Files embeds all SQL migration files so binaries can migrate automatically.
//
//go:embed *.sql
var Files embed.FS
