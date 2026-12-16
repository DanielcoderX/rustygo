package codec_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	rg "github.com/DanielcoderX/rustygo"
	"github.com/DanielcoderX/rustygo/codec"
)

// TestJSONScannerZeroHeapAllocs verifies the STABILITY.md zero-copy invariant:
// scanning performs no Go heap allocations once a Scope exists.
func TestJSONScannerZeroHeapAllocs(t *testing.T) {
	raw := []byte(`{"user":"Alice","id":1024,"active":true,"city":"Tehran","n":null,"f":-1.5e3,"empty":""}`)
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

func TestMsgPackDecoderZeroHeapAllocs(t *testing.T) {
	enc := codec.NewMsgPackEncoder()
	enc.EncodeMapHeader(3)
	enc.EncodeString("name")
	enc.EncodeString("rustygo")
	enc.EncodeString("empty")
	enc.EncodeString("")
	enc.EncodeString("bin")
	enc.EncodeBytes([]byte("payload"))
	data := enc.Bytes()

	arena := rg.NewArena(1 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	dec := codec.NewMsgPackDecoder(data)
	allocs := testing.AllocsPerRun(100, func() {
		dec.Reset(data)
		n, err := dec.DecodeMapHeader()
		if err != nil || n != 3 {
			t.Fatalf("map header: n=%d err=%v", n, err)
		}
		if _, err := dec.DecodeString(scope); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeString(scope); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeString(scope); err != nil {
			t.Fatal(err)
		}
		if s, err := dec.DecodeString(scope); err != nil || s != "" {
			t.Fatalf("empty str: %q %v", s, err)
		}
		if _, err := dec.DecodeString(scope); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeBytes(scope); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("MsgPackDecoder allocated %v heap objects per run, want 0", allocs)
	}
}

func TestProtoDecoderZeroHeapAllocs(t *testing.T) {
	enc := codec.NewProtoEncoder()
	enc.EncodeVarint(1, 42)
	enc.EncodeString(2, "hello")
	enc.EncodeString(3, "")
	enc.EncodeBytes(4, []byte("bytes"))
	data := enc.Bytes()

	arena := rg.NewArena(1 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	dec := codec.NewProtoDecoder(data)
	allocs := testing.AllocsPerRun(100, func() {
		dec.Reset(data)
		for dec.HasMore() {
			fnum, wt, err := dec.NextField()
			if err != nil {
				t.Fatal(err)
			}
			switch fnum {
			case 1:
				if _, err := dec.DecodeVarint(); err != nil {
					t.Fatal(err)
				}
			case 2, 3:
				if _, err := dec.DecodeString(scope); err != nil {
					t.Fatal(err)
				}
			case 4:
				if _, err := dec.DecodeBytes(scope); err != nil {
					t.Fatal(err)
				}
			default:
				if err := dec.SkipField(wt); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	if allocs != 0 {
		t.Fatalf("ProtoDecoder allocated %v heap objects per run, want 0", allocs)
	}
}

func TestCodecReaderZeroHeapAllocs(t *testing.T) {
	var raw bytes.Buffer
	_ = binary.Write(&raw, binary.BigEndian, uint32(123))
	_ = binary.Write(&raw, binary.BigEndian, uint64(456))
	var vbuf [binary.MaxVarintLen64]byte
	vn := binary.PutUvarint(vbuf[:], 7890)
	raw.Write(vbuf[:vn])
	raw.WriteString("hello")
	payload := raw.Bytes()

	arena := rg.NewArena(1 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	br := bytes.NewReader(payload)
	cr := codec.NewReader(br)
	allocs := testing.AllocsPerRun(100, func() {
		br.Reset(payload)
		if v, err := cr.ReadUint32(); err != nil || v != 123 {
			t.Fatalf("u32=%d err=%v", v, err)
		}
		if v, err := cr.ReadUint64(); err != nil || v != 456 {
			t.Fatalf("u64=%d err=%v", v, err)
		}
		if v, err := cr.ReadVarint(); err != nil || v != 7890 {
			t.Fatalf("varint=%d err=%v", v, err)
		}
		if s, err := cr.ReadString(scope, 5); err != nil || s != "hello" {
			t.Fatalf("str=%q err=%v", s, err)
		}
	})
	if allocs != 0 {
		t.Fatalf("codec.Reader allocated %v heap objects per run, want 0", allocs)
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

func TestCodecEdgeCasesNoPanic(t *testing.T) {
	arena := rg.NewArena(64 * 1024)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	// Empty JSON string with non-nil Scope
	sc := codec.NewJSONScanner([]byte(`{"":""}`))
	for {
		_, _, err := sc.Next(scope)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("empty json string error: %v", err)
		}
	}

	// Empty MsgPack string (0xa0) & empty bin8 (0xc4 0x00)
	mp := codec.NewMsgPackDecoder([]byte{0xa0, 0xc4, 0x00})
	if s, err := mp.DecodeString(scope); err != nil || s != "" {
		t.Fatalf("msgpack empty str: %q %v", s, err)
	}
	if b, err := mp.DecodeBytes(scope); err != nil || len(b) != 0 {
		t.Fatalf("msgpack empty bin: %v %v", b, err)
	}

	// Protobuf varint length with MSB set (negative if cast to int64)
	negLen := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}
	pd := codec.NewProtoDecoder(negLen)
	if _, err := pd.DecodeString(scope); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("proto DecodeString overflow: got %v, want ErrUnexpectedEOF", err)
	}
	pd.Reset(negLen)
	if _, err := pd.DecodeBytes(scope); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("proto DecodeBytes overflow: got %v, want ErrUnexpectedEOF", err)
	}
	pd.Reset(negLen)
	if err := pd.SkipField(codec.WireBytes); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("proto SkipField overflow: got %v, want ErrUnexpectedEOF", err)
	}

	// WebSocket 64-bit length with MSB=1 (RFC 6455 violation)
	wsBad := []byte{0x82, 0x7f, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01}
	if _, err := codec.ReadWSFrame(bytes.NewReader(wsBad), scope); !errors.Is(err, codec.ErrMalformedWSFrame) {
		t.Fatalf("ws MSB=1 length: got %v, want ErrMalformedWSFrame", err)
	}
}
