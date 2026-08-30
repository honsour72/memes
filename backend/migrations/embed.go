// Package migrations exposes the *.sql migration files as an embedded
// filesystem so the runtime migrator (internal/migrate) can apply them
// without depending on the working directory or shipping loose files
// alongside the binary.
package migrations

import "embed"

// FS contains every *.sql file in this directory at build time. Files are
// The project currently keeps a single schema-only migration. Game content
// is managed manually through the admin panel.
//
//go:embed *.sql
var FS embed.FS
