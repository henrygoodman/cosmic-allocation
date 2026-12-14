// Package api exposes the shared HTTP contract to Go code. go:embed cannot reach outside a module,
// so api/ is its own tiny module; backends/go requires it through a replace directive.
package api

import _ "embed"

// OpenAPI is openapi.yaml, the contract every backend implements.
//
//go:embed openapi.yaml
var OpenAPI []byte
