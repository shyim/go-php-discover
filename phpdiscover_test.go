package phpdiscover

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func skipOnWindows(t *testing.T) {
	t.Helper()

	if runtime.GOOS == goosWindows {
		t.Skip("shell script fixtures are not portable to Windows")
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct{ in, want string }{
		{"PHP 8.2.3 (cli) (built: Jun 7 2023 08:23:10) ( NTS )", "8.2.3"},
		{"PHP 8.1.2-1ubuntu2.14 (cli) (built: ...)", "8.1.2-1ubuntu2.14"},
		{"PHP 7.4.33 (cli)", "7.4.33"},
		{"PHP 5.6.40 (cli)", "5.6.40"},
		{"PHP 8.3.0RC4 (cli)", "8.3.0RC4"},
		{"PHP 8.5.9 (cli) (built: Jul 28 2026 13:06:52) (NTS)", "8.5.9"},
	}

	for _, c := range cases {
		v, ok := parseVersion(c.in)

		if !ok {
			t.Errorf("parseVersion(%q): not parsed", c.in)

			continue
		}

		if got := v.String(); got != c.want {
			t.Errorf("parseVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	if _, ok := parseVersion("some random output"); ok {
		t.Error("parseVersion accepted non-PHP output")
	}
}

func TestVersionCompare(t *testing.T) {
	less := []struct{ a, b Version }{
		{Version{8, 1, 0, ""}, Version{8, 2, 0, ""}},
		{Version{8, 2, 1, ""}, Version{8, 2, 2, ""}},
		{Version{7, 4, 33, ""}, Version{8, 0, 0, ""}},
	}

	for _, c := range less {
		if got := c.a.Compare(c.b); got != -1 {
			t.Errorf("%v.Compare(%v) = %d, want -1", c.a, c.b, got)
		}

		if got := c.b.Compare(c.a); got != 1 {
			t.Errorf("%v.Compare(%v) = %d, want 1", c.b, c.a, got)
		}
	}

	eq := []struct{ a, b Version }{
		{Version{8, 2, 3, ""}, Version{8, 2, 3, "-1ubuntu2.14"}},
		{Version{8, 2, 3, "RC4"}, Version{8, 2, 3, ""}},
	}

	for _, c := range eq {
		if got := c.a.Compare(c.b); got != 0 {
			t.Errorf("%v.Compare(%v) = %d, want 0", c.a, c.b, got)
		}
	}
}

func TestPhpBinaryNameRe(t *testing.T) {
	match := []string{"php", "php8", "php8.2", "php8.2.3", "php-cli", "php8.2-cli", "php81"}
	noMatch := []string{
		"php-fpm", "php-cgi", "php-config", "phpize", "phpdbg",
		"php-fpm8.2", "php.ini", "phpunit", "phpt", "php-8.2", "php_8",
	}

	for _, name := range match {
		if !phpBinaryNameRe.MatchString(name) {
			t.Errorf("phpBinaryNameRe should match %q", name)
		}
	}

	for _, name := range noMatch {
		if phpBinaryNameRe.MatchString(name) {
			t.Errorf("phpBinaryNameRe should not match %q", name)
		}
	}
}

func TestKnownLocationGlobsAreGlobs(t *testing.T) {
	// sanity: the ported patterns must all be valid glob expressions
	for _, pattern := range knownLocationGlobs() {
		_, err := filepath.Match(pattern, "")
		if err != nil {
			t.Errorf("invalid glob %q: %v", pattern, err)
		}
	}
}

func TestDiscoverFromExtraDir(t *testing.T) {
	skipOnWindows(t)

	dir := t.TempDir()
	writeFakePHP(t, dir, "php8.2", "8.2.3")
	writeFakePHP(t, dir, "php8.1", "8.1.0")

	got := Discover(t.Context(),
		WithExtraDirs(dir),
		WithSources(SourceExtra),
	)

	if len(got) != 2 {
		t.Fatalf("expected 2 unique PHP binaries, got %d: %+v", len(got), got)
	}

	// sorted by version
	if got[0].Version.String() != "8.1.0" || got[1].Version.String() != "8.2.3" {
		t.Errorf("unexpected order: %s, %s", got[0].Version, got[1].Version)
	}
}

func TestDiscoverDeduplicatesSymlinks(t *testing.T) {
	skipOnWindows(t)

	dir := t.TempDir()
	writeFakePHP(t, dir, "php8.2", "8.2.3")

	err := os.Symlink(filepath.Join(dir, "php8.2"), filepath.Join(dir, "php"))
	if err != nil {
		t.Fatal(err)
	}

	got := Discover(t.Context(),
		WithExtraDirs(dir),
		WithSources(SourceExtra),
	)

	if len(got) != 1 {
		t.Fatalf("expected 1 unique PHP binary, got %d: %+v", len(got), got)
	}

	// the symlink and its target must be merged into one entry, keeping the
	// first discovered path
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	if got[0].OriginalPath != filepath.Join(dir, "php") {
		t.Errorf("OriginalPath = %q, want the symlink path %q", got[0].OriginalPath, filepath.Join(dir, "php"))
	}

	if got[0].Path != filepath.Join(realDir, "php8.2") {
		t.Errorf("Path = %q, want the resolved path %q", got[0].Path, filepath.Join(realDir, "php8.2"))
	}

	if got[0].Source != SourceExtra || got[0].IsSystem {
		t.Errorf("unexpected source/system flags: source=%q isSystem=%v", got[0].Source, got[0].IsSystem)
	}
}

func TestDiscoverWithoutSource(t *testing.T) {
	skipOnWindows(t)

	dir := t.TempDir()
	writeFakePHP(t, dir, "php", "8.2.3")

	got := Discover(t.Context(),
		WithExtraDirs(dir),
		WithSources(SourceExtra),
		WithoutSource(SourceExtra),
	)

	if len(got) != 0 {
		t.Fatalf("expected no results with extra dirs disabled, got %d", len(got))
	}
}

func TestDiscoverFromPathMarksSystem(t *testing.T) {
	skipOnWindows(t)

	dir := t.TempDir()
	writeFakePHP(t, dir, "php", "8.3.1")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	got := Discover(t.Context(),
		WithSources(SourcePath),
	)

	found := false

	for _, p := range got {
		if p.Version.String() == "8.3.1" && p.IsSystem && p.Source == SourcePath {
			found = true
		}
	}

	if !found {
		t.Errorf("expected a system PHP 8.3.1 found via PATH, got: %+v", got)
	}
}

func samplePHPs() []*PHP {
	return []*PHP{
		{Version: Version{8, 1, 0, ""}, Path: "/a"},
		{Version: Version{8, 2, 3, ""}, Path: "/b", IsSystem: true},
		{Version: Version{8, 2, 10, ""}, Path: "/c"},
	}
}

func TestLatest(t *testing.T) {
	if got := Latest(samplePHPs()); got == nil || got.Version.String() != "8.2.10" {
		t.Errorf("Latest = %v, want 8.2.10", got)
	}

	if got := Latest(nil); got != nil {
		t.Errorf("Latest(nil) = %v, want nil", got)
	}
}

func TestDefault(t *testing.T) {
	if got := Default(samplePHPs()); got == nil || got.Version.String() != "8.2.3" {
		t.Errorf("Default = %v, want system 8.2.3", got)
	}
}

func TestFindVersion(t *testing.T) {
	phps := samplePHPs()
	cases := []struct{ prefix, want string }{
		{"8", "8.2.10"},
		{"8.2", "8.2.10"},
		{"8.2.3", "8.2.3"},
		{"8.1", "8.1.0"},
		{"7", ""},
		{"banana", ""},
	}

	for _, c := range cases {
		got := FindVersion(phps, c.prefix)

		if c.want == "" {
			if got != nil {
				t.Errorf("FindVersion(%q) = %v, want nil", c.prefix, got)
			}

			continue
		}

		if got == nil || got.Version.String() != c.want {
			t.Errorf("FindVersion(%q) = %v, want %s", c.prefix, got, c.want)
		}
	}
}

func TestSort(t *testing.T) {
	phps := samplePHPs()
	Sort(phps)

	want := []string{"8.1.0", "8.2.3", "8.2.10"}

	for i, p := range phps {
		if p.Version.String() != want[i] {
			t.Errorf("after Sort, phps[%d] = %s, want %s", i, p.Version, want[i])
		}
	}
}

func writeFakePHP(t *testing.T, dir, name, version string) {
	t.Helper()

	content := "#!/bin/sh\necho 'PHP " + version + " (cli) (built: fake)'\n"

	err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Chmod(filepath.Join(dir, name), 0o755)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverTimeout(t *testing.T) {
	skipOnWindows(t)

	_, err := os.Stat("/bin/sh")
	if err != nil {
		t.Skip("/bin/sh not available")
	}

	dir := t.TempDir()
	// a "php" binary that hangs forever. The busy loop runs inside the shell
	// itself, so killing the process also closes the output pipe.
	hanging := "#!/bin/sh\nwhile :; do :; done\n"

	err = os.WriteFile(filepath.Join(dir, "php"), []byte(hanging), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Chmod(filepath.Join(dir, "php"), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	got := Discover(t.Context(),
		WithExtraDirs(dir),
		WithSources(SourceExtra),
		WithTimeout(200*time.Millisecond),
	)

	if len(got) != 0 {
		t.Errorf("hanging binary should have been skipped, got %d results", len(got))
	}
}

func TestWithTimeoutNonPositive(t *testing.T) {
	cfg := defaultConfig()
	WithTimeout(0)(cfg)

	if cfg.timeout != defaultTimeout {
		t.Errorf("WithTimeout(0) timeout = %v, want %v", cfg.timeout, defaultTimeout)
	}

	WithTimeout(-5 * time.Second)(cfg)

	if cfg.timeout != defaultTimeout {
		t.Errorf("WithTimeout(-5s) timeout = %v, want %v", cfg.timeout, defaultTimeout)
	}
}

func TestIsExecutableFileDirectory(t *testing.T) {
	dir := t.TempDir()
	if isExecutableFile(dir) {
		t.Errorf("isExecutableFile(%q) = true, want false for directory", dir)
	}
}

func TestDiscoverSiblingsWithCliSuffix(t *testing.T) {
	skipOnWindows(t)

	dir := t.TempDir()
	writeFakePHP(t, dir, "php8.2-cli", "8.2.3")
	writeFakePHP(t, dir, "php-fpm8.2", "8.2.3")
	writeFakePHP(t, dir, "phpize8.2", "8.2.3")

	got := Discover(t.Context(),
		WithExtraDirs(dir),
		WithSources(SourceExtra),
	)

	if len(got) != 1 {
		t.Fatalf("expected 1 PHP binary, got %d", len(got))
	}

	if got[0].FPMPath == "" {
		t.Error("expected FPMPath to be attached for php8.2-cli")
	}

	if got[0].PHPizePath == "" {
		t.Error("expected PHPizePath to be attached for php8.2-cli")
	}
}

func TestFindSystemPathLiteralPHP(t *testing.T) {
	skipOnWindows(t)

	dir1 := t.TempDir()
	dir2 := t.TempDir()
	writeFakePHP(t, dir1, "php8.2", "8.2.3")
	writeFakePHP(t, dir2, "php", "8.3.0")

	t.Setenv("PATH", dir1+string(os.PathListSeparator)+dir2)

	got := Discover(t.Context(),
		WithSources(SourcePath),
	)

	var sysPHP *PHP
	for _, p := range got {
		if p.IsSystem {
			sysPHP = p
		}
	}

	if sysPHP == nil {
		t.Fatal("expected system PHP to be marked")
	}

	if filepath.Base(sysPHP.OriginalPath) != "php" {
		t.Errorf("system PHP original path base = %q, want 'php'", filepath.Base(sysPHP.OriginalPath))
	}
}

