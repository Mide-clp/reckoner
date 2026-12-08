// Package migrations holds Reckoner's SQL, applied in file order on start.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
