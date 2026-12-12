package server

import (
	"io/fs"
	"net/http"

	"github.com/gofiber/fiber/v3"
	swaggerFiles "github.com/swaggo/files/v2"

	"github.com/magma-apps/magma-apps-be/docs"
)

func (s *httpServer) MountDocumentationRoutes() {
	const contentSecurityPolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
	for _, asset := range []struct {
		route, name, contentType string
		files                    fs.FS
	}{
		{"/docs", "swagger/index.html", "text/html; charset=utf-8", docs.Files},
		{"/docs/initialize.js", "swagger/initialize.js", "text/javascript; charset=utf-8", docs.Files},
		{"/docs/swagger-ui.css", "swagger-ui.css", "text/css; charset=utf-8", swaggerFiles.FS},
		{"/docs/swagger-ui-bundle.js", "swagger-ui-bundle.js", "text/javascript; charset=utf-8", swaggerFiles.FS},
		{"/openapi.yaml", "openapi.yaml", "application/yaml", docs.Files},
	} {
		s.app.Get(asset.route, func(ctx fiber.Ctx) error {
			content, err := fs.ReadFile(asset.files, asset.name)
			if err != nil {
				return err
			}
			ctx.Set(fiber.HeaderContentType, asset.contentType)
			if asset.route == "/docs" {
				ctx.Set("Content-Security-Policy", contentSecurityPolicy)
			}
			return ctx.Send(content)
		})
	}
	s.app.Get("/swagger", func(ctx fiber.Ctx) error {
		return ctx.Redirect().Status(http.StatusTemporaryRedirect).To("/docs")
	})
}
