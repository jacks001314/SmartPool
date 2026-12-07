package migrations

import "embed"

// FS contains the versioned SQL migrations bundled into the service binaries.
//
//go:embed *.sql
var FS embed.FS
