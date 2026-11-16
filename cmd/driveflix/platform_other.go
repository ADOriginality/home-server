//go:build !windows

package main

import (
	"fmt"
	"os"
)

func openBrowser(string) {}

func showMessage(title, text string, _ bool) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, text) }
