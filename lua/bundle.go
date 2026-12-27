// Package lua assembles a relocatable Rex module without an installation script.
package lua

import (
	"embed"
	"fmt"
	"io"
	"strings"
)

//go:embed bront.lua bront/*.lua
var files embed.FS

func Write(w io.Writer) error {
	paths, err := files.ReadDir("bront")
	if err != nil {
		return err
	}
	for _, p := range paths {
		src, err := files.ReadFile("bront/" + p.Name())
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "package.preload[%q] = function()\n%s\nend\n", "bront."+strings.TrimSuffix(p.Name(), ".lua"), src); err != nil {
			return err
		}
	}
	src, err := files.ReadFile("bront.lua")
	if err != nil {
		return err
	}
	_, err = w.Write(src)
	return err
}
