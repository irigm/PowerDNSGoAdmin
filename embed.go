package main

import (
	"embed"
	"io/fs"
)

// Директива all: обязательна — иначе файлы, начинающиеся с "_" или ".",
// (например, служебные файлы Vite) не попадут в бинарник.
//
//go:embed all:frontend/dist
var frontendAssets embed.FS

// frontendFS возвращает корень собранного SPA.
func frontendFS() fs.FS {
	sub, err := fs.Sub(frontendAssets, "frontend/dist")
	if err != nil {
		return nil
	}
	return sub
}
