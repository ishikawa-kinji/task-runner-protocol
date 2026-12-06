package main

import (
	"os"

	"trp/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], "", ""))
}
