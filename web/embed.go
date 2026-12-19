// Package web holds the built screens.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

func Dist() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // only possible if the path above is wrong
	}
	return sub
}
