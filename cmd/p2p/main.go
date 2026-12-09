package main

import (
	"os"

	"github.com/GuilhermePSF/p2p/internal/cli"
	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/gui"
	"github.com/GuilhermePSF/p2p/internal/logger"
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
