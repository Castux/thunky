package backend_test

// Space regression tests: loops that must run in constant space. Each program
// scans a long list (or counts down a long loop) and the test samples the Go heap
// while it runs. The bound is generous — these programs need a few MB, and every
// one of them used to hold hundreds of MB to a few GB, the whole list or one
// update frame per iteration — so it catches a leak without being sensitive to
// allocator noise. See joinUpdate in machine.go.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Castux/thunky/v2/internal/backend"
	"github.com/Castux/thunky/v2/internal/core"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
	"github.com/Castux/thunky/v2/internal/value"
)

const (
	spaceN     = 1000000
	spaceLimit = 64 << 20 // bytes of live heap
)

func TestConstantSpace(t *testing.T) {
	last := spaceN - 1
	cases := []struct{ name, src, want string }{
		// The composition `filter p *> headSafe`: the suspended match in headSafe
		// used to retain the unmemoised application, and through it the list.
		{"find", fmt.Sprintf("import list in list.range 0 %d > list.find (eq %d)", spaceN, last), fmt.Sprintf("Some %d", last)},
		// filter's else branch is returned through core.if's pattern variable f.
		{"filter", fmt.Sprintf("import list in list.range 0 %d > list.filter (eq %d)", spaceN, last), fmt.Sprintf("[%d]", last)},
		{"anyMatch", fmt.Sprintf("import list in list.range 0 %d > list.anyMatch (eq %d)", spaceN, last), "True"},
		// No list at all: one update frame per iteration was the whole leak.
		{"if-loop", fmt.Sprintf("import core in let loop = n -> if (eq 0 n) 0 (loop (sub 1 n)) in loop %d", spaceN), "0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, peak := runSampled(t, c.src)
			if got != c.want {
				t.Fatalf("result %s, want %s", got, c.want)
			}
			if peak > spaceLimit {
				t.Fatalf("live heap peaked at %d MB, limit %d MB", peak>>20, spaceLimit>>20)
			}
			t.Logf("peak live heap %d MB", peak>>20)
		})
	}
}

// runSampled compiles and runs src against ../../core, sampling the live heap
// every few milliseconds, and returns the fully forced result and the peak.
func runSampled(t *testing.T, src string) (string, uint64) {
	t.Helper()
	machine := compile(t, src)

	runtime.GC()
	var peak atomic.Uint64
	done := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		var ms runtime.MemStats
		for {
			runtime.ReadMemStats(&ms)
			if ms.HeapAlloc > peak.Load() {
				peak.Store(ms.HeapAlloc)
			}
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	result := value.StringifyValueFull(machine.Run())
	close(done)
	<-sampled
	return result, peak.Load()
}

func compile(t *testing.T, src string) *backend.Machine {
	t.Helper()
	prog := syntax.ParseProgram(syntax.LexContent("<space>", src))
	if prog == nil {
		t.Fatal("does not parse")
	}
	modules := map[string]*syntax.Module{}
	var load func(name string)
	load = func(name string) {
		if modules[name] != nil {
			return
		}
		path := filepath.Join("..", "..", "core", name+".þ")
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m := syntax.ParseModule(syntax.LexContent(path, string(text)))
		m.Name = name
		modules[name] = m
		for _, imp := range m.Imports {
			load(imp.Value)
		}
	}
	load(syntax.BuiltinModule)
	for _, imp := range prog.Imports {
		load(imp.Value)
	}
	resolution := syntax.Resolve(prog, modules)
	if resolution.Errors > 0 {
		t.Fatal("does not resolve")
	}
	if types.Check(prog, modules, resolution).Errors > 0 {
		t.Fatal("does not type-check")
	}
	mainCore, moduleCores := core.Lower(prog, modules, resolution)
	return backend.NewMachine(backend.Compile(mainCore, moduleCores, prog, modules))
}
