package main

import "testing"

func TestBenchRegexParsesLine(t *testing.T) {
	line := "BenchmarkJSONScannerArena-11    \t 7385887\t       149.2 ns/op\t     100 B/op\t       2 allocs/op"
	m := benchRegex.FindStringSubmatch(line)
	if m == nil {
		t.Fatal("no match")
	}
	if m[2] != "7385887" || m[3] != "149.2" || m[4] != "100" || m[5] != "2" {
		t.Fatalf("bad groups: %q", m)
	}
}

func TestBenchRegexWithoutMem(t *testing.T) {
	m := benchRegex.FindStringSubmatch("BenchmarkX-8  100  12.5 ns/op")
	if m == nil || m[4] != "" || m[5] != "" {
		t.Fatalf("got %q", m)
	}
}

func TestBenchRegexRejectsNoise(t *testing.T) {
	for _, l := range []string{"PASS", "ok  \tpkg\t1.0s", "goos: darwin"} {
		if benchRegex.MatchString(l) {
			t.Fatalf("matched noise %q", l)
		}
	}
}

func TestCleanBenchName(t *testing.T) {
	cases := map[string]string{
		"BenchmarkJSONScannerArena-11": "JSONScannerArena",
		"BenchmarkFoo":                 "Foo",
	}
	for in, want := range cases {
		if got := cleanBenchName(in); got != want {
			t.Fatalf("%q => %q, want %q", in, got, want)
		}
	}
}
