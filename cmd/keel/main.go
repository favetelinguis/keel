package main

import (
	"context"
	"os"

	"github.com/favetelinguis/keel/internal/cli"
)

func main() {
	if err := cli.Execute(context.Background(), cli.DefaultOptions(), nil); err != nil {
		os.Exit(cli.ExitCode(err))
	}
}
