// Package docs serves the interactive API reference and its OpenAPI specification.
package docs

import (
	"embed"
	"net/http"

	swaggerFiles "github.com/swaggo/files/v2"
)

//go:embed index.html openapi.json
var pages embed.FS

func Register(mux *http.ServeMux) {
	mux.Handle("GET /docs/assets/", http.StripPrefix("/docs/assets/", http.FileServerFS(swaggerFiles.FS)))
	mux.Handle("GET /docs/", http.StripPrefix("/docs/", http.FileServerFS(pages)))
	mux.Handle("GET /swagger", http.RedirectHandler("/docs/", http.StatusMovedPermanently))
	mux.Handle("GET /swagger/", http.RedirectHandler("/docs/", http.StatusMovedPermanently))
}
