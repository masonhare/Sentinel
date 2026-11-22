//go:build !windows

package cli

import "io"

func enableANSI(io.Writer) bool { return true }
