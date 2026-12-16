package codec_test

import (
	"testing"

	rg "github.com/DanielcoderX/rustygo"
	"github.com/DanielcoderX/rustygo/codec"
)

// TestJSONScannerZeroHeapAllocs verifies the STABILITY.md zero-copy invariant:
// scanning performs no Go heap allocations once a Scope exists.
func TestJSONScannerZeroHeapAllocs(t *testing.T) {
	raw := []byte(`{"user":"Alice","id":1024,"active":true,"city":"Tehran","n":null,"f":-1.5e3}`)
	arena := rg.NewArena(1 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	allocs := testing.AllocsPerRun(100, func() {
		sc := codec.NewJSONScanner(raw)
		for {
			if _, _, err := sc.Next(scope); err != nil {
				break
			}
		}
	})
	if allocs != 0 {
		t.Fatalf("JSONScanner allocated %v heap objects per run, want 0", allocs)
	}
}

func TestJSONNumberToken(t *testing.T) {
	sc := codec.NewJSONScanner([]byte(`[12, -3.5]`))
	var nums []string
	for {
		tok, v, err := sc.Next(nil)
		if err != nil {
			break
		}
		if tok == codec.JSONTokenNumber {
			nums = append(nums, v)
		}
	}
	if len(nums) != 2 || nums[0] != "12" || nums[1] != "-3.5" {
		t.Fatalf("got %v", nums)
	}
}

func TestAllocSliceValueZeroHeapAllocs(t *testing.T) {
	arena := rg.NewArena(1 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	type pt struct{ X, Y int64 }
	allocs := testing.AllocsPerRun(100, func() {
		s := rg.AllocSlice[byte](scope, 64)
		v := rg.AllocValue[pt](scope)
		s[0] = 1
		v.X = 2
	})
	if allocs != 0 {
		t.Fatalf("AllocSlice/AllocValue allocated %v heap objects per run, want 0", allocs)
	}
}
