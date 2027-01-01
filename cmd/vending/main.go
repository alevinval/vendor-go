package main

import (
	"os"

	"github.com/alevinval/vendor-go/pkg/cmd"
	"github.com/alevinval/vendor-go/pkg/vending"
)

func main() {
	root := cmd.NewCobraCommand(
		cmd.WithCommandName("vending"),
		cmd.WithPreset(&vending.DefaultPreset{}),
	)
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
