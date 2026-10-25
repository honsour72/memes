// Package migrations exposes the *.sql migration files as an embedded
// filesystem so the runtime migrator (internal/migrate) can apply them
// without depending on the working directory or shipping loose files
// alongside the binary.
package migrations

import "embed"

// FS contains every *.sql migration in this directory at build time.
// The baseline is followed by additive migrations for released installations.
// Game content is managed through the admin panel.
//
//go:embed *.sql
var FS embed.FS
