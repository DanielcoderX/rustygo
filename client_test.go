package rustygo_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rg "github.com/DanielcoderX/rustygo"
)

func TestReadResponseBodyZeroCopy(t *testing.T) {
	expectedPayload := strings.Repeat("zero-copy-payload-chunk-", 500) // ~12KB
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, expectedPayload)
	}))
	defer ts.Close()

	arena := rg.NewArena(64 * 1024)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	resp, err := http.Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}

	body, err := rg.ReadResponseBody(resp, scope, 1024*1024)
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}

	if string(body) != expectedPayload {
		t.Fatalf("payload mismatch: len(got)=%d len(want)=%d", len(body), len(expectedPayload))
	}
}

func TestClientGetScope(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"status":"ok"}`)
	}))
	defer ts.Close()

	arena := rg.NewArena(16 * 1024)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	body, resp, err := rg.DefaultClient.GetScope(context.Background(), ts.URL, scope)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if string(body) != `{"status":"ok"}` {
		t.Fatalf("expected {\"status\":\"ok\"}, got %q", string(body))
	}
}

type reusableBody struct {
	r bytes.Reader
}

func (b *reusableBody) Read(p []byte) (int, error) { return b.r.Read(p) }
func (b *reusableBody) Close() error               { return nil }

func TestReadResponseBodyZeroHeapAllocs(t *testing.T) {
	payload := bytes.Repeat([]byte("zero-copy-http-body-"), 100) // 2KB
	arena := rg.NewArena(4 << 20)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	rb := &reusableBody{}
	resp := &http.Response{
		ContentLength: int64(len(payload)),
		Body:          rb,
	}

	allocs := testing.AllocsPerRun(100, func() {
		rb.r.Reset(payload)
		got, err := rg.ReadResponseBody(resp, scope, 64*1024)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(payload) {
			t.Fatalf("len=%d want %d", len(got), len(payload))
		}
	})
	if allocs != 0 {
		t.Fatalf("ReadResponseBody allocated %v heap objects per run, want 0", allocs)
	}
}

func TestReadResponseBodyMaxBytes(t *testing.T) {
	arena := rg.NewArena(64 * 1024)
	defer arena.Close()
	scope := arena.EnterScope()
	defer scope.Exit()

	rb := &reusableBody{}
	rb.r.Reset([]byte("1234567890"))
	resp := &http.Response{ContentLength: -1, Body: rb}
	got, err := rg.ReadResponseBody(resp, scope, 10)
	if err != nil || string(got) != "1234567890" {
		t.Fatalf("exact limit: got=%q err=%v", got, err)
	}

	rb.r.Reset([]byte("12345678901"))
	if _, err := rg.ReadResponseBody(resp, scope, 10); !errors.Is(err, rg.ErrResponseBodyTooLarge) {
		t.Fatalf("over limit: got %v, want ErrResponseBodyTooLarge", err)
	}
}
