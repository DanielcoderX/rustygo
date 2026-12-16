//go:build !race

package codec_test

import (
	"testing"

	rg "github.com/DanielcoderX/rustygo"
	"github.com/DanielcoderX/rustygo/codec"
)

// TestEnterScopeJSONScannerZeroHeapAllocs verifies that a local EnterScope/Exit
// pair stays stack-allocated (0 Go heap allocs end-to-end) in normal builds.
// Excluded under -race because race instrumentation inflates atomic inline cost.
func TestEnterScopeJSONScannerZeroHeapAllocs(t *testing.T) {
	raw := []byte(`{"user":"Alice","id":1024,"active":true,"empty":""}`)
	arena := rg.NewArena(1 << 20)
	defer arena.Close()

	allocs := testing.AllocsPerRun(100, func() {
		scope := arena.EnterScope()
		sc := codec.NewJSONScanner(raw)
		for {
			if _, _, err := sc.Next(scope); err != nil {
				break
			}
		}
		scope.Exit()
	})
	if allocs != 0 {
		t.Fatalf("EnterScope+JSONScanner allocated %v heap objects per run, want 0", allocs)
	}
}
