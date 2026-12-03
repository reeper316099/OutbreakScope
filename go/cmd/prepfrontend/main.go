// prepfrontend turns the built web UI (the output of the Vite build, a folder with index.html and assets) into the folder the
// desktop app embeds: it copies the files and adds the bridge script to the page. It is a Go program so the desktop build
// needs no Node tooling of its own.
// Usage (from the go/ folder): go run ./cmd/prepfrontend <built-renderer-folder> [destination, default frontend/dist]
package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed shim.js
var shim []byte

const shimName = "outbreakscope-shim.js"

// copyTree copies every file of src into dst.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: prepfrontend <built-renderer-folder> [destination]")
		os.Exit(2)
	}
	src := os.Args[1]
	dst := "frontend/dist"
	if len(os.Args) > 2 {
		dst = os.Args[2]
	}
	index, err := os.ReadFile(filepath.Join(src, "index.html"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "no index.html in", src)
		os.Exit(1)
	}
	if err := os.RemoveAll(dst); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := copyTree(src, dst); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	page := string(index)
	tag := `<script src="./` + shimName + `"></script>`
	if !strings.Contains(page, "<head>") {
		fmt.Fprintln(os.Stderr, "index.html has no <head>")
		os.Exit(1)
	}
	// The bridge must run before the page's own (deferred module) script, so it goes first in <head>.
	page = strings.Replace(page, "<head>", "<head>\n    "+tag, 1)
	if err := os.WriteFile(filepath.Join(dst, "index.html"), []byte(page), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(dst, shimName), shim, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.WriteFile(filepath.Join(dst, ".gitkeep"), nil, 0o644)
	fmt.Println("prepared", dst)
}
