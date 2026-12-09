//go:build embedui

package main

import (
	"embed"
	"io/fs"
)

// Populated by scripts/package-windows.sh from frontend/dist.
//
//go:embed all:webui
var embeddedWebUI embed.FS

func embeddedFrontend() fs.FS {
	sub, err := fs.Sub(embeddedWebUI, "webui")
	if err != nil {
		return nil
	}
	return sub
}
