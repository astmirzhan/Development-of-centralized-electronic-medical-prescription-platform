// Package api embeds the OpenAPI 3.1 contract for serving via the HTTP server.
package api

import _ "embed"

// OpenAPISpec holds the embedded OpenAPI 3.1 YAML specification.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
