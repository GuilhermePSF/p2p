package main

import (
	"os"

	"playp2p/internal/cli"
	"playp2p/internal/facade"
	"playp2p/internal/gui"
	"playp2p/internal/logger"
)

func main() {
	if len(os.Args) == 1 {
		engine := facade.NewEngine(logger.DefaultLogger)
		if err := gui.Run(engine); err != nil {
			os.Exit(1)
		}
		return
	}

	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
