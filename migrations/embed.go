package migrations

import "embed"

// FS embeds all SQL migration files into the Go binary so deployments need no external migration files.
//
//go:embed *.sql
var FS embed.FS
