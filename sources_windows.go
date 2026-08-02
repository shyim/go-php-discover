//go:build windows

package phpdiscover

import (
	"context"
	"os"
	"path/filepath"
)

// discoverWellKnown scans well-known installation directories for PHP
// binaries on Windows (XAMPP, Cygwin, Chocolatey, WAMP, MAMP, Herd).
func (d *discoverer) discoverWellKnown(ctx context.Context) {
	root := os.Getenv("SystemDrive")
	if root == "" {
		// Well-known Windows stacks (XAMPP, WAMP, …) install on the system
		// drive. Prefer C: over the process cwd volume so a shell on D:
		// still finds C:\xampp, C:\wamp64, etc.
		root = "C:"
	}
	sys := root + string(filepath.Separator)

	// XAMPP
	d.addBinDir(filepath.Join(sys, "xampp", "php"), SourceXAMPP)

	// Cygwin
	d.addBinDir(filepath.Join(sys, "cygwin64", "bin"), SourceCygwin)
	d.addBinDir(filepath.Join(sys, "cygwin", "bin"), SourceCygwin)

	// Chocolatey (C:\tools\php82\php.exe)
	d.addGlob(filepath.Join(sys, "tools", "php*", "php.exe"), SourceChocolatey)

	// WAMP
	d.addGlob(filepath.Join(sys, "wamp64", "bin", "php", "php*", "php.exe"), SourceWAMP)
	d.addGlob(filepath.Join(sys, "wamp", "bin", "php", "php*", "php.exe"), SourceWAMP)

	// MAMP
	d.addGlob(filepath.Join(sys, "mamp", "bin", "php", "php*", "php.exe"), SourceMAMP)

	// Herd
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		d.addBinDir(filepath.Join(home, ".config", "herd", "bin"), SourceHerd)
	}
}
