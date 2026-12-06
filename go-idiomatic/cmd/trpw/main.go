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
		Presenter: trp.NewGuiPresenter(),
	}
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
