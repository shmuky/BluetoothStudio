package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:assets
var embedded embed.FS

// FS returns the embedded frontend assets filesystem rooted at assets/.
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "assets")
	if err != nil {
		return nil
	}
	return sub
}
