# RustyGo 🚀 `v1.1.1 GA`

[![CI](https://github.com/DanielcoderX/rustygo/actions/workflows/ci.yml/badge.svg)](https://github.com/DanielcoderX/rustygo/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/release-v1.1.1%20GA-blue.svg)](https://github.com/DanielcoderX/rustygo/releases)
[![Stability](https://img.shields.io/badge/SemVer-2.0.0-green.svg)](STABILITY.md)

**Zero-cost memory primitives, Static Single Assignment (SSA) lifetime analysis, and transparent compiler integration for Go.**

RustyGo brings determinism and massive memory footprint reductions to Go by abstracting away the Garbage Collector. It proves allocation lifetimes statically using Static Single Assignment (SSA) dataflow verification, automatically routing safe allocations to thread-local arenas while preserving standard heap fallbacks for unsafe memory. Guaranteed 100% backward-compatible under the [SemVer 2.0 Stability Contract](STABILITY.md). Explore the full [Zero-GC Gateway Microservice Showcase](example/gateway).

---

## 🏛️ Architecture

```mermaid
flowchart TD
    subgraph BuildSystem["Build System Interception"]
        Cmd["go build / rustygoc"] --> ToolExec["-toolexec Compiler Interceptor"]
    end

    subgraph AnalysisEngine["Static Analysis Core (golang.org/x/tools/go/analysis)"]
        ToolExec --> SSA["SSA Program Extractor"]
        SSA --> Discovery["Allocation Discovery Pass"]
        Discovery --> Summaries["Inter-Procedural Function Summaries"]
        Summaries --> Lifetime["Graph-Based Lifetime & Alias Checker"]
        Lifetime --> Escape["Escape Classifier (SAFE / UNSAFE / UNKNOWN)"]
    end

    subgraph TransformationEngine["Code Transformation & Execution"]
        Escape -->|SAFE -> Arena| Rewriter["AST Arena Rewriter"]
        Escape -->|UNSAFE -> Heap| Fallback["Standard Go Heap Fallback"]
        Rewriter --> Runtime["Thread-Local Bump Arena (rg.Arena)"]
        Fallback --> GoGC["Go Runtime Garbage Collector"]
    end

    subgraph StandaloneVet["CI/CD Driver"]
        VetCmd["rustygo-vet ./..."] --> AnalysisEngine
    end
```

### Component Breakdown
1. **`-toolexec` Interceptor (`compilerplugin`)**: Intercepts `go tool compile` invocations transparently during standard `go build`.
2. **Allocation Discovery (`internal/analysis/allocation`)**: Discovers candidate allocations (`new`, `make`, composite literals) and tags them with stable IDs.
3. **Function Summaries (`internal/analysis/summary`)**: Computes inter-procedural parameter escape and return flow summaries across package boundaries.
4. **Lifetime Checker (`internal/analysis/lifetime`)**: Builds path-compressed flow graphs tracking aliases, field stores, channels, and lexical regions (`Function -> Block -> Loop -> Scope`).
5. **Escape Classifier (`internal/analysis/escape`)**: Maps findings into optimization directives (`SAFE -> Arena`, `UNSAFE -> Heap`, `UNKNOWN -> Heap`).
6. **AST Arena Rewriter (`internal/analysis/rewrite`)**: Source-to-source AST rewriter that transparently injects `rustygo` arena setups and allocation calls.
7. **Standalone Vet Driver (`cmd/rustygo-vet`)**: Packageable `go/analysis` vet driver for CI/CD pipelines and linters (`golangci-lint`).

---

## 📊 Performance & Formal Proposal

- 📜 **[PROPOSAL.md](PROPOSAL.md)**: Read our formal Go Design Proposal detailing the SSA lifetime evaluation pipeline, safety fallbacks, and zero-breaking-change guarantees.
- 🏗️ **[ARCHITECTURE.md](ARCHITECTURE.md)**: Details the single source of truth static analysis pipeline and component flow.
- ⚡ **[BENCHMARKS.md](BENCHMARKS.md)**: View comprehensive benchmark measurements, system specs, and reproduction instructions.

### Benchmark Highlights (Measured: August 30, 2026 on `go1.25.2 windows/amd64`, AMD Ryzen 7 7435HS)

| Strategy | Latency (`ns/op`) | Memory (`B/op`) | Heap Allocs (`allocs/op`) | Speedup vs Heap |
| :--- | :--- | :--- | :--- | :--- |
| **`rustygo.LocalArena` (Unsync Pointer Bump)** | **3.20 ns** | **0 B** | **0 allocs** | **~15.8x faster** |
| **RustyGo Thread-Local Arena (`Arena.TryAlloc`)** | **5.40 ns** | **0 B** | **0 allocs** | **~9.4x faster** |
| **RustyGo Zero-Copy JSON Scanner (`codec.JSONScanner`)** | **239.8 ns** | **100 B** | **2 allocs** | **~4.0x faster** |
| **Standard Go Heap Allocation (`make([]byte, 256)`)** | **50.80 ns** | **256 B** | **1 allocs** | Baseline |
| **Standard Go JSON (`encoding/json.Unmarshal`)** | **955.1 ns** | **280 B** | **7 allocs** | Baseline |

> *Note: As of `v1.1.1`, both `Arena.EnterScope` (when local) and `codec.JSONScanner` perform **0 B/op, 0 allocs/op** (`codec/alloc_test.go`). The table row above is from the original `v1.0.0` Ryzen baseline prior to the stack-allocated `Scope` and zero-copy number-token fixes.*

> *Note: Microbenchmarks measure isolated allocation latency and deallocation overhead under synthetic loop conditions, not full end-to-end application throughput.*

---

## ⚡ Innovative Capabilities

### 1. `LocalArena` (Single-Goroutine Unsync Bump Allocator)
For dedicated goroutines or thread-pinned workers, `LocalArena` skips all mutex and atomic CAS instructions, achieving sub-4ns pointer bump latency:
```go
la := rustygo.NewLocalArena(64 * 1024)
defer la.Close()

buf := la.Alloc(128)
alignedBuf := la.AllocCacheAligned(256) // 64-byte L1 cacheline aligned
la.Reset()                              // Instant zero-cost reuse
```

### 2. Zero-Copy JSON Tokenizer (`codec/json`)
Decode incoming JSON streams directly into arena storage using zero-copy `unsafe.String` slices without triggering Go GC allocations:
```go
scanner := codec.NewJSONScanner(payload)
for {
    tokType, val, err := scanner.Next(scope)
    if err == io.EOF { break }
    if tokType == codec.JSONTokenKey {
        _, val, _ := scanner.Next(scope)
        // val is stored directly in arena memory
    }
}
```

### 3. Request-Scoped HTTP & Context Integration
Bind arenas directly to `context.Context` and HTTP request lifecycles:
```go
// HTTP Server with automatic request-scope arena cleanup:
http.Handle("/api", rustygo.HTTPMiddleware(arena)(myHandler))

func myHandler(w http.ResponseWriter, r *http.Request) {
    scope, _ := rustygo.ScopeFromContext(r.Context())
    buf := scope.Alloc(1024) // Auto-recycled when HTTP request returns!
}
```

### 4. Hardware Guard Pages & Memory Poisoning
- **Hardware Guard Pages (`WithGuardPages(true)`)**: Maps trailing memory pages with `PAGE_NOACCESS` (Windows) / `PROT_NONE` (Unix). Buffer overruns immediately trigger hardware `SIGSEGV` instead of silent heap corruption.
- **ASan Scope Poisoning (`WithPoisonOnScopeExit(0xDE)`)**: Fills freed memory on scope exit with `0xDE` to trap use-after-scope reads and writes in test environments.

### 5. Compile-time Pragma Directives (`//rustygo:arena`)
Enforce Rust-like lifetime guarantees in pure Go. When annotated with `//rustygo:arena`, `rustygo-vet` halts the build if an allocation escapes its lexical scope:
```go
//rustygo:arena
ptr := new(MyStruct) // Verified by linter! Build fails if ptr escapes.
```

### 6. SWAR 64-Bit Vector Accelerated JSON Scanner
`codec.JSONScanner` uses SIMD-Within-A-Register (SWAR) 64-bit vector arithmetic to process string tokens 8 bytes per clock cycle, bypassing byte-by-byte loops and delivering up to 4x faster throughput on long payload fields.

### 7. Zero-Copy MessagePack Codec (`codec/msgpack`)
Full binary deserialization with direct `*rustygo.Scope` storage binding for strings and byte slices without heap escapes:
```go
dec := codec.NewMsgPackDecoder(data)
mapLen, _ := dec.DecodeMapHeader()
key, _ := dec.DecodeString(scope) // Zero-alloc string stored directly in scope
val, _ := dec.DecodeBytes(scope)  // Zero-alloc raw payload
```

### 8. Lock-Free Sharded Arena Pool (`ShardedArenaPool`)
Eliminates cross-CPU mutex contention for high-concurrency server workloads by partitioning pre-warmed slabs into shards scaled to `runtime.GOMAXPROCS`:
```go
pool := rustygo.NewShardedArenaPool(64*1024, 32)
defer pool.Close()

_ = pool.WithScope(func(s *rustygo.Scope) error {
    slice := rustygo.AllocSlice[byte](s, 4096)
    return process(slice)
})
```

### 9. Self-Calibrating Auto-Tuned Arenas (`autotune`)
Eliminates chunk re-allocation overhead by tracking call-site peak usage via exponential moving averages, auto-sizing subsequent arena allocations:
```go
_ = rustygo.WithAutoTunedScope("handle_request", func(s *rustygo.Scope) error {
    buf := rustygo.AllocSlice[byte](s, dynamicSize)
    return handle(buf)
})
```

### 10. Zero-Copy Protobuf Wire Parser (`codec/proto`)
Low-level wire parser decoding varints, ZigZag integers, and length-delimited sub-messages directly into `*rustygo.Scope`:
```go
dec := codec.NewProtoDecoder(data)
for dec.HasMore() {
    fieldNum, wireType, _ := dec.NextField()
    switch fieldNum {
    case 1: name, _ := dec.DecodeString(scope) // Zero-alloc string stored in scope
    case 2: payload, _ := dec.DecodeBytes(scope)
    }
}
```

### 11. Arena-Backed Zero-Copy Buffer (`ArenaBuffer`)
Arena-native alternative to `bytes.Buffer` and `strings.Builder`. All backing memory is allocated from an arena `Scope`, completely bypassing the Go runtime garbage collector:
```go
buf := rustygo.NewArenaBuffer(scope, 64)
buf.WriteString("hello ")
buf.WriteInt(2026)
str := buf.String() // Zero-copy string pointing directly to arena memory!
```

### 12. Prometheus & OpenTelemetry Observability (`metrics`)
Export real-time memory telemetry and GC-bypass counters to Prometheus collectors:
```go
http.Handle("/metrics", rustygo.MetricsHandler())
```

### 13. Golangci-Lint Integration (`cmd/golangci-lint-rustygo`)
Run `rustygo-vet` as a standard private plugin directly within `golangci-lint run`:
```yaml
# .golangci.yml
linters-settings:
  custom:
    rustygovet:
      path: path/to/golangci-lint-rustygo.so
      description: Verifies allocation lifetime safety and arena eligibility
```

### 14. Live Memory Inspector Dashboard (`/debug/rustygo/arenas`)
Visual HTML dashboard and JSON API endpoint inspecting live arenas, active scopes, and auto-tuner call-site calibrations:
```go
rustygo.RegisterDebugHandler(http.DefaultServeMux)
```

### 15. Zero-Copy HTTP Client Transport (`client`)
Stream incoming HTTP response bodies directly into an arena `*Scope`, completely bypassing `io.ReadAll` heap allocations:
```go
body, resp, err := rustygo.DefaultClient.GetScope(ctx, "https://api.example.com/data", scope)
```

### 16. Zero-GC Generational LRU Cache (`cache`)
Store key-value entries in rotating arena generations without triggering Go GC pointer-scanning pauses:
```go
cache := rustygo.NewArenaCache(16 * 1024 * 1024) // 16MB per generation
cache.Set("user:100", payload)
val, ok := cache.GetScope("user:100", scope) // Zero-alloc copy into scope
```

### 17. Escape Suppression Pragmas (`//rustygo:trust` & `//rustygo:ignore`)
Exempt deliberate low-level unsafe pointer operations, Cgo bindings, or FFI boundaries from linter errors:
```go
//rustygo:trust
ptr := (*Node)(unsafe.Pointer(&buf[0])) // Bypasses linter escape report
```

### 18. Automated Benchmark Matrix CLI (`cmd/rustygo-bench`)
Generate markdown comparison tables comparing Go standard library vs RustyGo:
```bash
go run ./cmd/rustygo-bench -pkg=./codec -benchtime=1s
```

### 19. WebAssembly & WASI Edge Runtime Support (`arena_wasm.go`)
Native fallback allocator compiled for `GOOS=js GOARCH=wasm` and `GOOS=wasip1` edge workers.

### 20. Deterministic Transaction Checkpointing (`Savepoint` / `Rollback`)
Instant zero-copy rollback of arena state for ACID database transactions, parser backtracks, and undo operations without deep memory cloning:
```go
sp := arena.Savepoint()
err := arena.Transaction(func(a *rustygo.Arena) error {
    buf := a.Alloc(1024)
    if err := process(buf); err != nil {
        return err // Automatically rolled back!
    }
    return nil // Committed!
})
```

### 21. Zero-Copy WebSocket Streaming Frame Codec (`codec/ws`)
RFC 6455 WebSocket frame reader and writer with in-place 64-bit SIMD/SWAR XOR unmasking directly into `*rustygo.Scope`:
```go
frame, err := codec.ReadWSFrame(conn, scope) // Payload allocated directly in scope
_ = codec.WriteWSFrame(conn, codec.WSOpText, true, payload, &mask)
```

### 22. C-ABI Shared Library for Polyglot FFI (`cmd/librustygo`)
C-callable dynamic library export (`librustygo.so` / `.dll` / `.dylib`) allowing Rust (`extern "C"`), C++, and Python to consume RustyGo's arena engines.

### 23. Architecture-Accelerated 64-bit SIMD Vector Search (`codec/simd`)
SWAR bitmask vector search scanning 8 bytes per step to locate quotes, escapes, and delimiters up to 4x faster than byte-by-byte loops.

### 24. Concurrency & Scope Leak Fuzzing Harness
Continuous stress testing suite simulating concurrent out-of-order scope exits, double exits, and memory poisoning validation under 10k goroutines.





---

## 🛠️ Usage & Developer Tooling

### 1. Interactive Analysis Output (`-rustygo-explain`)

Run builds with the `-rustygo-explain` flag to inspect SSA analysis decisions directly in your terminal:

```bash
# Install rustygoc wrapper
go install ./compilerplugin/cmd/rustygoc

# Run build with interactive analysis logging
rustygoc build -rustygo-explain ./...
```

**Output Example:**
```text
[SAFE]   main.go:42: Allocation of 'Buffer' -> Bound to Thread-Local Arena
[UNSAFE] main.go:88: Allocation of 'Data' Escapes -> Reason: Channel send across goroutine boundary
[UNKNOWN] main.go:104: Allocation of 'Config' -> Lifetime unproven
```

### 2. Standalone CI/CD Linter (`rustygo-vet`)

Packageable analyzer using `golang.org/x/tools/go/analysis` for GitHub Actions or `golangci-lint`:

```bash
# Install rustygo-vet
go install ./cmd/rustygo-vet

# Run static vet analysis on any module
rustygo-vet ./...
```

---

## 🧠 Programmatic Analysis API

You can invoke the pipeline programmatically in your own Go tools:

```go
package main

import (
    "golang.org/x/tools/go/ssa"
    "rustygo/internal/analysis/pipeline"
)

func AnalyzeProgram(prog *ssa.Program) {
    res, err := pipeline.Run(prog)
    if err != nil {
        panic(err)
    }

    for _, dec := range res.Decisions {
        println("Allocation ID:", dec.Allocation.ID)
        println("Decision:", dec.Decision)
        println("Reason:", dec.Reason)
    }
}
```

---

## 🛡️ Safety Philosophy

> **"RustyGo never optimizes unless safety can be proven."**
> 
> An allocation status of `UNKNOWN` is treated exactly like `UNSAFE` (fallback to standard Go heap allocation).

---

## 🚦 Current Status

```
[x] Dynamic slab growth & geometric doubling
[x] LocalArena unsynchronized bump allocator
[x] Zero-copy JSON streaming tokenizer
[x] Request-scoped context & HTTP middleware
[x] Hardware guard pages (PROT_NONE) & memory poisoning
[x] Compile-time pragma directives (//rustygo:arena)
[x] SSA lifetime analysis & escape classifier
[x] Standalone vet driver (rustygo-vet)
[x] Interactive explain flag (-rustygo-explain)
[x] Formal Go design proposal (PROPOSAL.md)
[ ] Upstream golang.org/x/tools analyzer contribution
```

---

## 🤝 Contributing

Repository structure:
- `cmd/rustygo-vet/`: Standalone `go/analysis` vet checker CLI driver.
- `compilerplugin/`: `-toolexec` compiler interceptor and `rustygoc` CLI.
- `codec/`: Zero-copy stream and JSON parsing utilities.
- `internal/analysis/`: Modular SSA dataflow, lifetime, escape, summary, and rewrite packages.
- `rustygo_test/`: Unit, concurrency, and high-memory benchmarks.
