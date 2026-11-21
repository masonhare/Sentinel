// sentinel-email-setup migrates the existing sender locally without sending mail.
package main

import (
	"fmt"
	"os"
	"project-sentinel/internal/portal"
)

func main() {
	ready, err := portal.PrepareManagedSender(".sentinel/shared/email", ".sentinel/live/portal", ".sentinel/demo/portal")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Sentinel service sender configured: %t\n", ready)
}
