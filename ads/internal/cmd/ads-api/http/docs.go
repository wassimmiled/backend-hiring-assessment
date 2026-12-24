package http

import (
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/specs"
)

// swaggerUIPage renders the OpenAPI document with Swagger UI, loaded from a CDN.
//
// The version is pinned and each file carries its Subresource Integrity hash: the browser refuses a file that is not exactly the one that was reviewed, so a compromised CDN cannot run its own script on this page. To upgrade, change the version and recompute both hashes:
//
//	curl -s https://cdn.jsdelivr.net/npm/swagger-ui-dist@<version>/<file> | openssl dgst -sha384 -binary | openssl base64 -A
const swaggerUIPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Ads API</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/swagger-ui.css"
        integrity="sha384-z/AtSaOHGn5MJ5auAHXUypohywlIWLBZo1jeGmhdpVIbCnFhxAH92cwdV41oyINc" crossorigin="anonymous">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/swagger-ui-bundle.js"
          integrity="sha384-fUpRgC19yPykTqzdrUbdAg8NTiu16NEKf9U12J+IJWCg8/1mEI8f2+PEIz60Wyd+" crossorigin="anonymous"></script>
  <script>
    window.ui = SwaggerUIBundle({url: "/openapi.yaml", dom_id: "#swagger-ui", persistAuthorization: true, tryItOutEnabled: true});
  </script>
</body>
</html>
`

// handlerOpenAPI serves GET /openapi.yaml.
func handlerOpenAPI() http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/yaml")
		_, _ = rw.Write(specs.OpenAPI)
	}
}

// handlerDocs serves GET /docs, the interactive documentation.
func handlerDocs() http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = rw.Write([]byte(swaggerUIPage))
	}
}
