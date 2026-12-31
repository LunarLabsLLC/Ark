package contracts

import _ "embed"

//go:embed openapi.yaml
var OpenAPI []byte

//go:embed agents.yaml
var Agents []byte
