//go:build !windows

package phpdiscover

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// discoverWellKnown scans well-known installation directories for PHP
// binaries (Homebrew, Nix, phpbrew, phpenv, asdf-vm, MAMP, MacPorts, ...).
func (d *discoverer) discoverWellKnown(ctx context.Context) {
	d.discoverSystemSources(ctx)

	if runtime.GOOS == "linux" {
		d.discoverLinuxSources()
	}

	if runtime.GOOS == "darwin" {
		d.discoverDarwinSources()
	}
}

func (d *discoverer) discoverSystemSources(ctx context.Context) {
	home, _ := os.UserHomeDir()

	if d.sourceEnabled(SourceUsr) {
		d.addBinDir("/usr/bin", SourceUsr)
		d.addBinDir("/usr/local/bin", SourceUsr)
	}

	if d.sourceEnabled(SourceXAMPP) {
		d.addBinDir("/opt/lampp/bin", SourceXAMPP)
	}

	if home != "" {
		d.discoverUserHomeSources(home)
	}

	if d.sourceEnabled(SourceHomebrew) {
		if prefix := d.runCmd(ctx, "brew", "--cellar"); prefix != "" {
			d.addGlob(filepath.Join(prefix, "php*", "*", "bin", "php"), SourceHomebrew)
		}
	}

	if d.sourceEnabled(SourceNix) {
		if store := d.runCmd(ctx, "nix", "eval", "--raw", "--expr", "builtins.storeDir"); store != "" {
			d.addGlob(filepath.Join(store, "*-php-with-extensions-*", "bin", "php"), SourceNix)
			d.addGlob(filepath.Join(store, "*-php[0-9][0-9]-with-extensions-*", "bin", "php"), SourceNix)
		}
	}

	if d.sourceEnabled(SourceAsdf) {
		if loc := d.runCmd(ctx, "asdf", "where", "php"); loc != "" {
			d.addGlob(filepath.Join(filepath.Dir(loc), "*", "bin", "php"), SourceAsdf)
		}
	}
}

func (d *discoverer) discoverUserHomeSources(home string) {
	if d.sourceEnabled(SourcePhpbrew) {
		d.addGlob(filepath.Join(home, ".phpbrew", "php", "*", "bin", "php"), SourcePhpbrew)
	}

	if d.sourceEnabled(SourcePhpenv) {
		d.addGlob(filepath.Join(home, ".phpenv", "versions", "*", "bin", "php"), SourcePhpenv)
	}

	if d.sourceEnabled(SourceHerdLite) {
		d.addBinDir(filepath.Join(home, ".config", "herd-lite", "bin"), SourceHerdLite)
	}
}

func (d *discoverer) discoverLinuxSources() {
	if d.sourceEnabled(SourceRemi) {
		// Remi's RPM repository (/opt/remi/php82/root/usr/bin/php)
		d.addGlob(filepath.Join("/opt", "remi", "php*", "root", "usr", "bin", "php"), SourceRemi)
		// Ondrej PPA installs /usr/bin/php8.2, already covered by /usr/bin above.
	}
}

func (d *discoverer) discoverDarwinSources() {
	if d.sourceEnabled(SourceMacPorts) {
		// MacPorts (/opt/local/bin/php71)
		d.addBinDir("/opt/local/bin", SourceMacPorts)
	}

	if d.sourceEnabled(SourceMAMP) {
		// MAMP (/Applications/MAMP/bin/php/php8.2.9/bin/php)
		d.addGlob(filepath.Join("/Applications", "MAMP", "bin", "php", "*", "bin", "php"), SourceMAMP)
	}

	if d.sourceEnabled(SourceLiip) {
		// Liip PHP (https://php-osx.liip.ch/, /usr/local/php5-7.2.0RC1-20170907-205032/bin/php)
		d.addGlob(filepath.Join("/usr/local", "php5-*", "bin", "php"), SourceLiip)
	}
}

// runCmd runs an external discovery helper and returns its trimmed stdout,
// or "" when the command is not installed or fails.
func (d *discoverer) runCmd(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.timeout)

	defer cancel()

	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}

	s := strings.TrimSpace(string(out))
	if s == "" {
		return ""
	}

	// Helpers must return a single path; drop unexpected multi-line noise.
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}

	if s == "" || strings.ContainsRune(s, 0) || !filepath.IsAbs(s) {
		return ""
	}

	return s
}
