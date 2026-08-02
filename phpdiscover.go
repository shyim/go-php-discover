// Package phpdiscover finds all PHP binaries installed on the current machine.
//
// Every candidate is collected, verified and deduplicated. Candidates come
// from four places:
//
//   - every directory in $PATH (php, php8, php8.2, php8.2.3, php-cli, ...)
//   - the "known locations" used by hosting providers, turned into glob
//     patterns so that every installed version matches
//   - well-known installation directories (Homebrew, Nix, phpbrew, phpenv,
//     asdf-vm, MAMP, XAMPP, MacPorts, Ondrej PPA, Remi, Herd, ...)
//   - extra directories supplied by the caller
//
// Every candidate is verified by running `php --version` (with a timeout),
// and results are deduplicated by the resolved (real) path. Sibling binaries
// of the same installation (php-fpm, php-cgi, php-config, phpize, phpdbg)
// are attached when they exist.
//
// The package has no external dependencies.
package phpdiscover

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Logger receives human-readable progress messages during discovery.
type Logger func(format string, args ...any)

// Source names, describing where a PHP binary was found.
const (
	SourcePath          = "PATH"
	SourceUsr           = "/usr"
	SourceKnownLocation = "known-location"
	SourceHomebrew      = "homebrew"
	SourceNix           = "nix"
	SourceAsdf          = "asdf-vm"
	SourcePhpbrew       = "phpbrew"
	SourcePhpenv        = "phpenv"
	SourceMAMP          = "MAMP"
	SourceXAMPP         = "XAMPP"
	SourceMacPorts      = "MacPorts"
	SourceOndrej        = "ondrej-ppa"
	SourceRemi          = "remi"
	SourceLiip          = "Liip"
	SourceHerd          = "Herd"
	SourceHerdLite      = "herd-lite"
	SourceWAMP          = "WAMP"
	SourceCygwin        = "Cygwin"
	SourceChocolatey    = "chocolatey"
	SourceExtra         = "extra"
)

// PHP describes a single locally available PHP binary.
type PHP struct {
	// Path is the absolute path to the PHP binary with all symlinks resolved.
	Path string
	// OriginalPath is the path as it was discovered (may be a symlink).
	OriginalPath string
	// Version is the parsed version reported by `php --version`.
	Version Version
	// Source describes where this binary was found (see Source* constants).
	Source string
	// IsSystem is true for the first PHP binary found in $PATH.
	IsSystem bool

	// FPMPath, CGIPath, PHPConfigPath, PHPizePath and PHPdbgPath are sibling
	// binaries of the same PHP installation, when present.
	FPMPath       string
	CGIPath       string
	PHPConfigPath string
	PHPizePath    string
	PHPdbgPath    string
}

type config struct {
	logger      Logger
	timeout     time.Duration
	concurrency int
	extraDirs   []string
	skipSources map[string]bool
	onlySources map[string]bool
}

// Discovery defaults (mnd: named constants instead of magic numbers).
const (
	// defaultTimeout bounds each `php --version` probe.
	defaultTimeout = 5 * time.Second
	// defaultConcurrency caps the number of parallel probes.
	defaultConcurrency = 4
	// maxVersionComponents is the largest number of dot-separated components
	// accepted in a version prefix ("8", "8.2" or "8.2.3").
	maxVersionComponents = 3
)

func defaultConfig() *config {
	return &config{
		logger:      nil,
		timeout:     defaultTimeout,
		concurrency: defaultConcurrency,
		extraDirs:   nil,
		skipSources: make(map[string]bool),
		onlySources: nil,
	}
}

// Option customizes a discovery run.
type Option func(*config)

// WithLogger installs a logger that receives progress messages.
func WithLogger(l Logger) Option {
	return func(c *config) { c.logger = l }
}

// WithTimeout sets the maximum time a single `php --version` probe (or the
// brew/nix/asdf lookups) may take. Defaults to 5 seconds.
// Non-positive values keep the default timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *config) {
		if d <= 0 {
			d = defaultTimeout
		}

		c.timeout = d
	}
}

// WithConcurrency sets how many candidate binaries are probed in parallel.
// Defaults to 4.
func WithConcurrency(n int) Option {
	return func(c *config) {
		if n < 1 {
			n = 1
		}

		c.concurrency = n
	}
}

// WithExtraDirs adds directories that are scanned for php-like executables.
func WithExtraDirs(dirs ...string) Option {
	return func(c *config) { c.extraDirs = append(c.extraDirs, dirs...) }
}

// WithoutSource disables a discovery source (see Source* constants).
// It can be called multiple times.
func WithoutSource(name string) Option {
	return func(c *config) { c.skipSources[name] = true }
}

// WithSources restricts discovery to exactly the given sources (see Source*
// constants). When set, all other sources are ignored. It can be combined
// with WithoutSource to exclude individual sources from the allowlist.
func WithSources(sources ...string) Option {
	return func(c *config) {
		if c.onlySources == nil {
			c.onlySources = make(map[string]bool)
		}

		for _, s := range sources {
			c.onlySources[s] = true
		}
	}
}

// Discover returns all locally available PHP binaries, sorted by version.
//
// Discovery is best-effort: directories that cannot be read, binaries that
// fail to run or that do not respond with a PHP version are silently skipped.
// The context is used to bound the runtime of the probes; a canceled context
// stops new probes from being started but keeps the results found so far.
func Discover(ctx context.Context, opts ...Option) []*PHP {
	cfg := defaultConfig()
	for _, o := range opts {
		o(cfg)
	}

	d := &discoverer{cfg: cfg, candidates: nil, seen: make(map[string]bool)}
	candidates := d.enumerate(ctx)
	d.logf("probing %d candidate(s)", len(candidates))
	results := d.probeAll(ctx, candidates)

	return d.merge(results)
}

// Sort sorts a list of PHP binaries by version (ascending). Ties are broken
// by path.
func Sort(list []*PHP) {
	slices.SortFunc(list, func(a, b *PHP) int {
		if c := a.Version.Compare(b.Version); c != 0 {
			return c
		}

		return strings.Compare(a.Path, b.Path)
	})
}

// Latest returns the newest PHP binary of the list, or nil if it is empty.
func Latest(list []*PHP) *PHP {
	if len(list) == 0 {
		return nil
	}

	return slices.MaxFunc(list, func(a, b *PHP) int {
		return a.Version.Compare(b.Version)
	})
}

// FindVersion returns the newest PHP binary matching a version prefix such as
// "8", "8.2" or "8.2.3", or nil if none matches.
func FindVersion(list []*PHP, prefix string) *PHP {
	want, n, ok := parseVersionPrefix(prefix)
	if !ok {
		return nil
	}

	var best *PHP

	for _, p := range list {
		if !versionMatches(p.Version, want, n) {
			continue
		}

		if best == nil || p.Version.Compare(best.Version) > 0 {
			best = p
		}
	}

	return best
}

func parseVersionPrefix(prefix string) ([maxVersionComponents]int, int, bool) {
	prefix = strings.TrimSpace(prefix)

	var want [maxVersionComponents]int

	if prefix == "" {
		return want, 0, false
	}

	n := 0
	start := 0

	for i := 0; i <= len(prefix); i++ {
		if i == len(prefix) || prefix[i] == '.' {
			if n >= maxVersionComponents || start == i {
				return want, 0, false
			}

			v, err := strconv.Atoi(prefix[start:i])
			if err != nil {
				return want, 0, false
			}

			want[n] = v
			n++
			start = i + 1
		}
	}

	if n == 0 {
		return want, 0, false
	}

	return want, n, true
}

func versionMatches(v Version, want [maxVersionComponents]int, n int) bool {
	got := [maxVersionComponents]int{v.Major, v.Minor, v.Patch}

	return slices.Equal(got[:n], want[:n])
}

// Default returns the system PHP (the first one found in $PATH) if any,
// otherwise the newest available binary, or nil if none was found.
func Default(list []*PHP) *PHP {
	if idx := slices.IndexFunc(list, func(p *PHP) bool { return p.IsSystem }); idx >= 0 {
		return list[idx]
	}

	return Latest(list)
}
