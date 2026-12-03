package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"multi-wallet-cli/cli"
	"multi-wallet-cli/domain/errcodes"
)

func main() {
	setup := flag.Bool("setup", false, "run first-time wallet setup")
	flag.Parse()

	if err := cli.Run(context.Background(), cli.Options{Setup: *setup}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !errors.Is(err, errcodes.ErrInterrupted) {
			cli.WaitForExit()
		}
		os.Exit(1)
	}
}
