package phpdiscover

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// goosWindows avoids repeating the string literal (goconst).
const goosWindows = "windows"

// Server binary scores, used to rank duplicate installations (mnd).
const (
	scoreNone = iota
	scoreCGI
	scoreFPM
)

// phpBinaryNameRe matches the names of PHP CLI binaries like php, php8,
// php8.2, php8.2.3, php8.2-cli. It deliberately does not match php-fpm,
// php-cgi, php-config, phpize or phpdbg.
var phpBinaryNameRe = regexp.MustCompile(`^php(?:\d+(?:\.\d+){0,2})?(?:-cli)?$`)

func isPHPBinaryName(name string) bool {
	if runtime.GOOS == goosWindows {
		if !strings.HasSuffix(name, ".exe") {
			return false
		}

		name = strings.TrimSuffix(name, ".exe")
	}

	if !strings.HasPrefix(name, "php") {
		return false
	}

	rest := name[3:]

	if rest == "" || rest == "-cli" {
		return true
	}

	return hasValidPHPVersionSuffix(rest)
}

func hasValidPHPVersionSuffix(rest string) bool {
	dots := 0
	digits := 0
	i := 0

	for i < len(rest) {
		ch := rest[i]
		if ch >= '0' && ch <= '9' {
			digits++
			i++

			continue
		}

		if ch == '.' {
			if digits == 0 || dots >= 2 {
				return false
			}

			dots++
			digits = 0
			i++

			continue
		}

		break
	}

	if digits == 0 && dots > 0 {
		return false
	}

	rest = rest[i:]

	return rest == "" || rest == "-cli"
}

// candidate is a not-yet-verified path that might be a PHP binary.
type candidate struct {
	path   string
	source string
}

type discoverer struct {
	cfg        *config
	candidates []candidate
	seen       map[string]bool
}

func (d *discoverer) logf(format string, args ...any) {
	if d.cfg.logger != nil {
		d.cfg.logger(format, args...)
	}
}

func (d *discoverer) sourceEnabled(source string) bool {
	if d.cfg.skipSources[source] {
		return false
	}

	if d.cfg.onlySources != nil && !d.cfg.onlySources[source] {
		return false
	}

	return true
}

// addCandidate registers a path for probing, unless it was already registered
// or its source was disabled.
func (d *discoverer) addCandidate(path, source string) {
	if !d.sourceEnabled(source) {
		return
	}

	if d.seen[path] {
		return
	}

	d.seen[path] = true

	d.candidates = append(d.candidates, candidate{path: path, source: source})
}

// addBinDir registers every php-like executable inside dir.
func (d *discoverer) addBinDir(dir, source string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		d.logf("skip %s: %v", dir, err)

		return
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}

		if isPHPBinaryName(e.Name()) {
			d.addCandidate(filepath.Join(dir, e.Name()), source)
		}
	}
}

// addGlob registers every path matching the glob pattern.
func (d *discoverer) addGlob(pattern, source string) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return
	}

	for _, m := range matches {
		if isPHPBinaryName(filepath.Base(m)) {
			d.addCandidate(m, source)
		}
	}
}

func (d *discoverer) enumerate(ctx context.Context) []candidate {
	d.discoverPath()
	d.discoverKnownLocations()
	d.discoverWellKnown(ctx)

	for _, dir := range d.cfg.extraDirs {
		d.addBinDir(dir, SourceExtra)
	}

	return d.candidates
}

// discoverPath scans every directory in $PATH.
func (d *discoverer) discoverPath() {
	pathEnv := os.Getenv("PATH")

	if runtime.GOOS == goosWindows {
		if p := os.Getenv("Path"); p != "" {
			pathEnv = p
		}
	}

	seenDirs := make(map[string]bool)

	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}

		resolvedDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			// Still scan the original PATH entry; only symlink-based
			// deduplication is unavailable for this dir.
			resolvedDir = filepath.Clean(dir)
		}

		if seenDirs[resolvedDir] {
			continue
		}

		seenDirs[resolvedDir] = true

		d.addBinDir(dir, SourcePath)
	}
}

// probe verifies a single candidate by running `php --version` on it.
func (d *discoverer) probe(ctx context.Context, c candidate) *PHP {
	realPath, err := filepath.EvalSymlinks(c.path)
	if err != nil {
		d.logf("skip %s: %v", c.path, err)

		return nil
	}

	if !isExecutableFile(realPath) {
		d.logf("skip %s: not executable", c.path)

		return nil
	}

	version, ok := d.runVersion(ctx, realPath)
	if !ok {
		d.logf("skip %s: not a PHP binary", c.path)

		return nil
	}

	p := &PHP{
		Path:          realPath,
		OriginalPath:  c.path,
		Version:       version,
		Source:        c.source,
		IsSystem:      false,
		FPMPath:       "",
		CGIPath:       "",
		PHPConfigPath: "",
		PHPizePath:    "",
		PHPdbgPath:    "",
	}

	d.discoverSiblings(p, realPath)

	d.logf("found PHP %s at %s (%s)", version.String(), realPath, c.source)

	return p
}

func isExecutableFile(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}

	if fi.IsDir() || fi.Mode()&os.ModeType != 0 {
		return false
	}

	if runtime.GOOS == goosWindows {
		return true
	}

	return fi.Mode()&0o111 != 0
}

func (d *discoverer) runVersion(ctx context.Context, path string) (Version, bool) {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.timeout)

	defer cancel()

	cmd := exec.CommandContext(ctx, path, "--version")

	out, err := cmd.CombinedOutput()
	if err != nil {
		d.logf("skip %s: %v", path, err)

		return Version{}, false
	}

	return parseVersion(string(out))
}

// discoverSiblings attaches php-fpm, php-cgi, php-config, phpize and phpdbg
// of the same installation, when they exist next to the PHP binary.
func (d *discoverer) discoverSiblings(p *PHP, phpPath string) {
	dir := filepath.Dir(phpPath)
	base := filepath.Base(phpPath)
	parent := filepath.Dir(dir)

	siblingBase := strings.TrimSuffix(base, ".exe")
	siblingBase = strings.TrimSuffix(siblingBase, "-cli")

	checkSibling("fpm", &p.FPMPath, dir, parent, siblingBase)
	checkSibling("cgi", &p.CGIPath, dir, parent, siblingBase)
	checkSibling("config", &p.PHPConfigPath, dir, parent, siblingBase)
	checkSibling("phpize", &p.PHPizePath, dir, parent, siblingBase)
	checkSibling("phpdbg", &p.PHPdbgPath, dir, parent, siblingBase)
}

func checkSibling(tool string, target *string, dir, parent, siblingBase string) {
	var names []string

	switch tool {
	case "phpize", "phpdbg":
		names = []string{
			strings.Replace(siblingBase, "php", tool, 1),
			tool,
		}
	default:
		// fpm/cgi/config: php-fpm8.2 and php8.2-fpm
		names = []string{
			strings.Replace(siblingBase, "php", "php-"+tool, 1),
			siblingBase + "-" + tool,
			"php-" + tool,
		}
	}

	for _, name := range names {
		if checkCandidateSibling(name, target, dir, parent) {
			return
		}
	}
}

func checkCandidateSibling(name string, target *string, dir, parent string) bool {
	candidates := []string{
		filepath.Join(dir, "sbin", name),
		filepath.Join(dir, name),
		filepath.Join(parent, "sbin", name),
	}

	if runtime.GOOS == goosWindows && !strings.HasSuffix(name, ".exe") {
		name += ".exe"
		candidates = []string{
			filepath.Join(dir, name),
			filepath.Join(parent, name),
		}
	}

	for _, cand := range candidates {
		if resolved, ok := resolveSibling(cand); ok {
			*target = resolved

			return true
		}
	}

	return false
}

func resolveSibling(path string) (string, bool) {
	fi, err := os.Stat(path)

	if err != nil || fi.IsDir() {
		return "", false
	}

	if runtime.GOOS != goosWindows && fi.Mode()&0o111 == 0 {
		return "", false
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, true
	}

	return filepath.Clean(path), true
}

// probeAll probes all candidates concurrently and returns one result per
// candidate, in candidate order.
func (d *discoverer) probeAll(ctx context.Context, candidates []candidate) []*PHP {
	results := make([]*PHP, len(candidates))
	sem := make(chan struct{}, d.cfg.concurrency)

	var wg sync.WaitGroup

	for i, c := range candidates {
		wg.Add(1)

		go func(i int, c candidate) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()

			case <-ctx.Done():
				return
			}

			results[i] = d.probe(ctx, c)
		}(i, c)
	}

	wg.Wait()

	return results
}

func findSystemPath(results []*PHP) string {
	idx := slices.IndexFunc(results, func(p *PHP) bool {
		if p == nil || p.Source != SourcePath {
			return false
		}

		base := filepath.Base(p.OriginalPath)

		return base == "php" || base == "php.exe"
	})

	if idx >= 0 {
		return results[idx].Path
	}

	first := slices.IndexFunc(results, func(p *PHP) bool {
		return p != nil && p.Source == SourcePath
	})

	if first >= 0 {
		return results[first].Path
	}

	return ""
}

// merge deduplicates probed results by their resolved path, prefers entries
// with more server binaries (fpm > cgi > none) and marks the first PHP found
// in $PATH as the system PHP.
func (d *discoverer) merge(results []*PHP) []*PHP {
	systemPath := findSystemPath(results)

	merged := make([]*PHP, 0, len(results))
	seen := make(map[string]int) // resolved path -> index in merged

	for _, p := range results {
		if p == nil {
			continue
		}

		if idx, ok := seen[p.Path]; ok {
			if better(p, merged[idx]) {
				merged[idx] = p
			}

			continue
		}

		seen[p.Path] = len(merged)

		merged = append(merged, p)
	}

	Sort(merged)

	for _, p := range merged {
		if p.Path == systemPath {
			p.IsSystem = true

			break
		}
	}

	return merged
}

// serverScore ranks an installation by its server binaries: fpm > cgi > none.
func serverScore(p *PHP) int {
	if p.FPMPath != "" {
		return scoreFPM
	}

	if p.CGIPath != "" {
		return scoreCGI
	}

	return scoreNone
}

// better reports whether the new entry should replace the existing one for
// the same resolved path. An entry with more server binaries wins; on a tie
// the entry found via $PATH wins.
func better(next, current *PHP) bool {
	newScore := serverScore(next)
	oldScore := serverScore(current)

	if newScore != oldScore {
		return newScore > oldScore
	}

	return next.Source == SourcePath && current.Source != SourcePath
}
