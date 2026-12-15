package urlmapping

import "embed"

//go:embed migrations/*.cql
var Migrations embed.FS
