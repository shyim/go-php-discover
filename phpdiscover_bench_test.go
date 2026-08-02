package phpdiscover

import (
	"testing"
)

func BenchmarkParseVersion(b *testing.B) {
	out := "PHP 8.2.3 (cli) (built: Jun 7 2023 08:23:10) ( NTS )"

	b.ResetTimer()

	for b.Loop() {
		_, _ = parseVersion(out)
	}
}

func BenchmarkIsPHPBinaryName(b *testing.B) {
	names := []string{"php", "php8", "php8.2", "php8.2.3", "php-cli", "php8.2-cli", "php81", "php-fpm", "phpunit"}

	b.ResetTimer()

	for b.Loop() {
		for _, name := range names {
			_ = isPHPBinaryName(name)
		}
	}
}

func BenchmarkSort(b *testing.B) {
	sample := samplePHPs()

	b.ResetTimer()

	for b.Loop() {
		list := make([]*PHP, len(sample))
		copy(list, sample)
		Sort(list)
	}
}

func BenchmarkFindVersion(b *testing.B) {
	phps := samplePHPs()

	b.ResetTimer()

	for b.Loop() {
		_ = FindVersion(phps, "8.2")
	}
}

func BenchmarkVersionString(b *testing.B) {
	v := Version{Major: 8, Minor: 2, Patch: 3, Extra: "-1ubuntu2.14"}

	b.ResetTimer()

	for b.Loop() {
		_ = v.String()
	}
}
