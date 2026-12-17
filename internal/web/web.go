// Package web holds the embedded client files.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the build output of the Vite project in web/.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // The embed directive names dist, so Sub cannot fail.
	}
	return sub
}
