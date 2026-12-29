package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// Separate Nova's in-process work from OS process startup and external programs.
func BenchmarkProject(b *testing.B) {
	for _, tc := range []struct{ lang, file, content string }{
		{"go", "go.mod", "module example.org/bench\n\ngo 1.20\n"},
		{"node", "package.json", `{"name":"fixture","scripts":{"dev":"node server.js","test":"node --test"}}`},
	} {
		dir := b.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.content), 0600); err != nil {
			b.Fatal(err)
		}
		b.Run(tc.lang+"/detect", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				p, err := detectProject(dir)
				if err != nil || p.Language != tc.lang {
					b.Fatalf("language=%q error=%v", p.Language, err)
				}
			}
		})
		b.Run(tc.lang+"/plan", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				p, err := planOnboarding(dir, false)
				if err != nil || !p.NewMetadata || len(p.Commands) != 1 {
					b.Fatalf("plan=%v error=%v", p, err)
				}
			}
		})
	}
}
