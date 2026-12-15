// Command shrike is the CLI + TUI for Vicharak Shrike FPGA boards.
package main

import (
	"os"

	"github.com/AnirudhGirish/shrike-tui/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
