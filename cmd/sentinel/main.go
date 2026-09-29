package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "sentinel failed: %v\n", err)
		os.Exit(1)
	}
}

func run() (err error) {
	sentinel, err := app.New(config.LoadFromEnv())
	if err != nil {
		return err
	}
	// Close before main calls os.Exit, including when Run fails.
	defer func() { err = errors.Join(err, sentinel.Close()) }()
	return sentinel.Run(context.Background(), os.Stdout)
}
