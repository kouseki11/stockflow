// Package migrations exposes the SQL files that docker-compose mounts into
// the Postgres init directory, so tests can build the same schema.
package migrations

import _ "embed"

//go:embed 001_schema.sql
var Schema string

//go:embed 002_seed.sql
var Seed string
