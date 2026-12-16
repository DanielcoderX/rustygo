package rustygo

import (
	"errors"
	"testing"
)

func TestMarkRoundTripLargeOffset(t *testing.T) {
	cases := []struct {
		idx int
		off uint64
	}{
		{0, 0},
		{1, 1},
		{3, 1 << 32},           // would be truncated with a 32-bit layout
		{7, (1 << 32) + 12345}, // > 4 GiB offset
		{1000, markOffsetMask},
	}
	for _, c := range cases {
		idx, off := parseMark(makeMark(c.idx, c.off))
		if idx != c.idx || off != c.off {
			t.Fatalf("roundtrip (%d,%d) => (%d,%d)", c.idx, c.off, idx, off)
		}
	}
}

func TestNewChunkTooLarge(t *testing.T) {
	if ^uint(0)>>32 == 0 {
		t.Skip("32-bit platform")
	}
	_, err := newChunk(int(maxChunkSize)+1, false)
	if !errors.Is(err, ErrChunkTooLarge) {
		t.Fatalf("want ErrChunkTooLarge, got %v", err)
	}
}

func TestNewArenaOrErr(t *testing.T) {
	if _, err := NewArenaOrErr(0); !errors.Is(err, ErrInvalidAllocSize) {
		t.Fatalf("size 0: got %v", err)
	}
	if _, err := NewLocalArenaOrErr(-1); !errors.Is(err, ErrInvalidAllocSize) {
		t.Fatalf("local size -1: got %v", err)
	}
	a, err := NewArenaOrErr(4096)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	m := a.Mark()
	_ = a.Alloc(128)
	if err := a.Rewind(m); err != nil {
		t.Fatal(err)
	}
	if a.UsedBytes() != 0 {
		t.Fatalf("used=%d after rewind", a.UsedBytes())
	}
}

func TestLeakMetricOnFinalizerPathCounterExists(t *testing.T) {
	before := GlobalMetrics.Snapshot().LeakedArenas
	GlobalMetrics.RecordArenaLeaked()
	if GlobalMetrics.Snapshot().LeakedArenas != before+1 {
		t.Fatal("leak counter not incremented")
	}
}
