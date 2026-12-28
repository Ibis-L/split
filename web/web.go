// Package web holds the built interface inside the Go binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Files is the content of dist.
func Files() (fs.FS, error) { return fs.Sub(dist, "dist") }
