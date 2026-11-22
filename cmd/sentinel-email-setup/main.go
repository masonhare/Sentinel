// sentinel-email-setup migrates the existing sender locally without sending mail.
package main

import (
	"flag"
	"fmt"
	"os"
	"project-sentinel/internal/portal"
)

func main() {
	sender := flag.String("sender", "", "operator-owned Gmail sender (omit to keep the saved sender)")
	flag.Parse()
	if *sender != "" {
		if err := os.Setenv("SENTINEL_SENDER_ADDRESS", *sender); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	ready, err := portal.PrepareManagedSender(".sentinel/shared/email", ".sentinel/live/portal", ".sentinel/demo/portal")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Sentinel service sender configured: %t\n", ready)
}
