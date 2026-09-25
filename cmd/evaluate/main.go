// Command evaluate prints a controlled fixture evaluation as JSON.
package main

import (
	"context"
	"fmt"
	"os"

	"project-sentinel/internal/evaluate"
)

func main() {
	report, err := evaluate.Run(context.Background())
	if err == nil {
		err = report.WriteJSON(os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "evaluation failed:", err)
		os.Exit(1)
	}
	if report.Totals.FalsePositives > 0 || report.Totals.FalseNegatives > 0 {
		os.Exit(1)
	}
}
