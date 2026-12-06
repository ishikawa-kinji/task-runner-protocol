package main

import (
	"context"
	"os"
	"os/signal"

	"trp-idiomatic/internal/trp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	app := trp.App{
		Presenter: trp.ConsolePresenter{
			Out: os.Stdout,
			Err: os.Stderr,
		},
	}
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
