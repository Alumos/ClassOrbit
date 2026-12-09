//go:build !embedui

package main

import "io/fs"

// Docker and development builds serve the frontend from PUBLIC_DIR.
func embeddedFrontend() fs.FS { return nil }
