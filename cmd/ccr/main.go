package main

import (
	"os"

	"github.com/ccremote/ccr/internal/app"
)

func main() { os.Exit(app.Main(os.Args[1:])) }
