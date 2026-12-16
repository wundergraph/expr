//go:build go1.24

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// Measure a standalone executable so the test framework does not affect
// method retention or the live heap. Pass build tags through GOFLAGS.
func BenchmarkMethodFootprint(b *testing.B) {
	exe := filepath.Join(b.TempDir(), "methods")
	if out, err := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", exe, ".").CombinedOutput(); err != nil {
		b.Fatalf("build: %v\n%s", err, out)
	}
	info, err := os.Stat(exe)
	if err != nil {
		b.Fatal(err)
	}
	readHeap := func() int64 {
		out, err := exec.Command(exe).Output()
		if err != nil {
			b.Fatal(err)
		}
		n, err := strconv.ParseInt(string(bytes.TrimSpace(out)), 10, 64)
		if err != nil {
			b.Fatal(err)
		}
		return n
	}
	readHeap()
	var heap int64
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		heap += readHeap()
	}
	b.ReportMetric(0, "ns/op")
	b.ReportMetric(float64(info.Size()), "binary-B")
	b.ReportMetric(float64(heap)/float64(b.N), "heap-B")
}
