// Command phpdiscover lists all PHP binaries found on the current machine.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	phpdiscover "github.com/shyim/go-php-discover"
)

func main() {
	if !run() {
		os.Exit(1)
	}
}

func run() bool {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	phps := phpdiscover.Discover(ctx)
	if len(phps) == 0 {
		fmt.Println("no PHP binaries found")

		return false
	}

	for _, p := range phps {
		marker := ""

		if p.IsSystem {
			marker = " (system)"
		}

		fmt.Printf("PHP %s%s\n", p.Version.String(), marker)
		fmt.Printf("  path:    %s\n", p.Path)

		if p.OriginalPath != p.Path {
			fmt.Printf("  via:     %s\n", p.OriginalPath)
		}

		fmt.Printf("  source:  %s\n", p.Source)

		if p.FPMPath != "" {
			fmt.Printf("  fpm:     %s\n", p.FPMPath)
		}

		if p.CGIPath != "" {
			fmt.Printf("  cgi:     %s\n", p.CGIPath)
		}

		if p.PHPConfigPath != "" {
			fmt.Printf("  config:  %s\n", p.PHPConfigPath)
		}

		if p.PHPizePath != "" {
			fmt.Printf("  phpize:  %s\n", p.PHPizePath)
		}

		if p.PHPdbgPath != "" {
			fmt.Printf("  phpdbg:  %s\n", p.PHPdbgPath)
		}
	}

	return true
}
