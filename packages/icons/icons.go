// Package icons embeds the Standard Notes icon set used by the desktop client.
package icons

import (
	"bytes"
	"embed"
	"fyne.io/fyne/v2"
)

//go:embed src/Icons/*.svg logo.svg
var files embed.FS

func Resource(name string) fyne.Resource {
	file := "src/Icons/ic-" + name + ".svg"
	if name == "logo" {
		file = "logo.svg"
	}
	data, err := files.ReadFile(file)
	if err != nil {
		panic(err)
	}
	// The upstream SVG sprite inherits the foreground fill from its enclosing view.
	data = bytes.ReplaceAll(data, []byte(`fill="none"`), []byte(`fill="#596372"`))
	return fyne.NewStaticResource(name+".svg", data)
}
