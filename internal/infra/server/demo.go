package server

import (
	"embed"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

//go:embed demo/*
var demoFiles embed.FS

func (s *httpServer) mountCommandCenterDemo() {
	for _, asset := range []struct{ path, file, contentType string }{
		{"/demo/command-center", "index.html", "text/html; charset=utf-8"},
		{"/demo/command-center.css", "dashboard.css", "text/css; charset=utf-8"},
		{"/demo/command-center.js", "dashboard.js", "text/javascript; charset=utf-8"},
	} {
		s.app.Get(asset.path, func(ctx fiber.Ctx) error {
			content, err := demoFiles.ReadFile("demo/" + asset.file)
			if err != nil {
				return err
			}
			ctx.Set(fiber.HeaderContentType, asset.contentType)
			ctx.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https://a.basemaps.cartocdn.com; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
			return ctx.Status(http.StatusOK).Send(content)
		})
	}
}
