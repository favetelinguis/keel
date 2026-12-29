package main

import (
	"context"
	"os"

	"github.com/favetelinguis/keel/internal/cli"
)

func main() {
	cmd := cli.NewRootCommand(cli.DefaultOptions())
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		os.Exit(cli.ExitCode(err))
	}
}
