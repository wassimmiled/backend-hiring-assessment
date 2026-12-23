// Package specs embeds the OpenAPI description of the API.
package specs

import _ "embed"

// OpenAPI is the OpenAPI 3 document of the API, in YAML.
//
//go:embed openapi.yaml
var OpenAPI []byte
