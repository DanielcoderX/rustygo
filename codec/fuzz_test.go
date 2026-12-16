package codec_test

import (
	"bytes"
	"testing"

	rg "github.com/DanielcoderX/rustygo"
	"github.com/DanielcoderX/rustygo/codec"
)

func FuzzJSONScanner(f *testing.F) {
	f.Add([]byte(`{"user":"Alice","id":1024,"empty":"","esc":"a\"b"}`))
	f.Add([]byte(`[1, -2.5e3, true, false, null, ""]`))
	f.Add([]byte(`"`))
	f.Add([]byte(`"\"`))

	f.Fuzz(func(t *testing.T, data []byte) {
		arena := rg.NewArena(64 * 1024)
		defer arena.Close()
		scope := arena.EnterScope()
		defer scope.Exit()

		sc := codec.NewJSONScanner(data)
		for i := 0; i < len(data)+2; i++ {
			if _, _, err := sc.Next(scope); err != nil {
				break
			}
		}
	})
}

func FuzzMsgPackDecoder(f *testing.F) {
	f.Add([]byte{0xa0, 0xc4, 0x00, 0xc0, 0xc2, 0xc3})
	f.Add([]byte{0xdb, 0xff, 0xff, 0xff, 0xff})
	f.Add([]byte{0xc6, 0xff, 0xff, 0xff, 0xff})

	f.Fuzz(func(t *testing.T, data []byte) {
		arena := rg.NewArena(64 * 1024)
		defer arena.Close()
		scope := arena.EnterScope()
		defer scope.Exit()

		d := codec.NewMsgPackDecoder(data)
		_, _ = d.DecodeString(scope)
		d.Reset(data)
		_, _ = d.DecodeBytes(scope)
		d.Reset(data)
		_, _ = d.DecodeInt()
		d.Reset(data)
		_, _ = d.DecodeFloat64()
		d.Reset(data)
		_, _ = d.DecodeArrayHeader()
		d.Reset(data)
		_, _ = d.DecodeMapHeader()
	})
}

func FuzzProtoDecoder(f *testing.F) {
	f.Add([]byte{0x08, 0x2a, 0x12, 0x05, 'h', 'e', 'l', 'l', 'o'})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	f.Add([]byte{0x12, 0x00})

	f.Fuzz(func(t *testing.T, data []byte) {
		arena := rg.NewArena(64 * 1024)
		defer arena.Close()
		scope := arena.EnterScope()
		defer scope.Exit()

		d := codec.NewProtoDecoder(data)
		for d.HasMore() {
			_, wt, err := d.NextField()
			if err != nil {
				break
			}
			switch wt {
			case codec.WireVarint:
				if _, err := d.DecodeVarint(); err != nil {
					return
				}
			case codec.WireBytes:
				if _, err := d.DecodeString(scope); err != nil {
					return
				}
			default:
				if err := d.SkipField(wt); err != nil {
					return
				}
			}
		}
	})
}

func FuzzReadWSFrame(f *testing.F) {
	f.Add([]byte{0x81, 0x05, 'h', 'e', 'l', 'l', 'o'})
	f.Add([]byte{0x82, 0x7f, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01})
	f.Add([]byte{0x81, 0x00})

	f.Fuzz(func(t *testing.T, data []byte) {
		// Cap input frame header claims to avoid huge OOM allocations from valid 64-bit length fields
		if len(data) >= 2 && (data[1]&0x7f) == 127 {
			// Still exercise MSB=1 rejection; reject >64KB non-MSB frames before ReadWSFrame allocates
			if len(data) >= 10 && data[2]&0x80 == 0 && (data[2]|data[3]|data[4]|data[5]|data[6]|data[7]) != 0 {
				return
			}
		}
		arena := rg.NewArena(128 * 1024)
		defer arena.Close()
		scope := arena.EnterScope()
		defer scope.Exit()

		_, _ = codec.ReadWSFrame(bytes.NewReader(data), scope)
	})
}
