// Package pinmaps embeds default io_map.pcf presets per board.
package pinmaps

import (
	"embed"
	"fmt"
)

//go:embed *.pcf
var files embed.FS

// Get returns the io_map.pcf preset for a board id.
func Get(board string) (string, error) {
	b, err := files.ReadFile(board + ".pcf")
	if err != nil {
		return "", fmt.Errorf("no pin map preset for board %q", board)
	}
	return string(b), nil
}
