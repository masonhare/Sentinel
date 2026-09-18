package main

import (
	"context"
	"fmt"
	"os"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
)

func main() {
	cfg := config.LoadFromEnv()
	sentinel := app.New(cfg)

	if err := sentinel.Run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "sentinel failed: %v\n", err)
		os.Exit(1)
	}
}
