package docs

import _ "embed"

// OpenAPISpec embeds docs/openapi.yaml directly into the compiled binary.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
