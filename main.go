package main

import (
	"os"

	"singularity-cli/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
