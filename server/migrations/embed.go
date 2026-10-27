package migrations

import "embed"

// Files contains the versioned database schema scripts shipped with the binaries.
//
//go:embed *.sql
var Files embed.FS
