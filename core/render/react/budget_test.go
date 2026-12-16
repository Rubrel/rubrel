package react

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/render"
)

// Spec: ADR-0039, rendering plan section 7 (milestone 10). The render budgets, measured through the
// real supervisor and the demo theme's real bundle, on the 200-block page of the editor's latency
// test. They are gates: a regression past a budget fails the Go job.

const (
	// Budgets of the rendering plan.
	renderP95Budget  = 50 * time.Millisecond
	roundTripBudget  = 40 * time.Millisecond // the plan targets 1 ms; see the comment on TestRoundTripBudget
	processMemoryKB  = 64 << 10
	poolMemoryKB     = 128 << 10
	warmupRenders    = 100
	measuredRenders  = 400
	largePageSection = 20
)

// largePage mirrors the editor's largeDocument(20): per section a heading, a paragraph, two columns
// of text, a theme block and a list; ten blocks each.
func largePage(sections int) render.View {
	p := func(text string) map[string]any {
		return map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}}}
	}
	item := func(text string) map[string]any { return map[string]any{"type": "listItem", "content": []any{p(text)}} }
	var content []any
	for i := 1; i <= sections; i++ {
		content = append(content, map[string]any{"type": "section", "content": []any{
			map[string]any{"type": "heading", "attrs": map[string]any{"level": 2}, "content": []any{map[string]any{"type": "text", "text": fmt.Sprintf("Section %d", i)}}},
			p(fmt.Sprintf("Introduction of section %d, long enough to wrap over more than one line in the editor frame.", i)),
			map[string]any{"type": "columns", "content": []any{
				map[string]any{"type": "column", "content": []any{p(fmt.Sprintf("Left column %d", i)), p("More text on the left.")}},
				map[string]any{"type": "column", "content": []any{p(fmt.Sprintf("Right column %d", i))}},
			}},
			map[string]any{"type": "hero", "attrs": map[string]any{"headline": fmt.Sprintf("Hero %d", i), "variant": "paper"}},
			map[string]any{"type": "bulletList", "content": []any{item("First point"), item("Second point")}},
		}})
	}
	fields, _ := json.Marshal(map[string]any{"title": "Large page", "body": map[string]any{"type": "doc", "content": content}})
	return render.View{Theme: render.ThemeRef{Name: "demo", Version: "0.1.0"}, Template: "entry", Locale: "en", Mode: render.Public,
		Entry: &render.EntryView{ID: "e", Collection: "pages", Slug: "large", Locale: "en", Status: "published", URL: "/large", Fields: fields}}
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	return sorted[min(len(sorted)-1, int(float64(len(sorted))*p))]
}

func measure(t testing.TB, e *Engine, v render.View, n int) []time.Duration {
	t.Helper()
	times := make([]time.Duration, 0, n)
	for range n {
		began := time.Now()
		if _, err := e.Render(t.Context(), v); err != nil {
			t.Fatal(err)
		}
		times = append(times, time.Since(began))
	}
	slices.Sort(times)
	return times
}

func TestRenderBudgets(t *testing.T) {
	e := startDemo(t, func(c *Config) { c.Processes = DefaultProcesses })
	v := largePage(largePageSection)
	measure(t, e, v, warmupRenders) // every process warm: JIT, caches, the heap at its working size
	times := measure(t, e, v, measuredRenders)
	p50, p95 := percentile(times, 0.5), percentile(times, 0.95)
	sizes, err := e.MemoryKB(t.Context())
	if err != nil || len(sizes) != DefaultProcesses {
		t.Fatalf("memory: %v %v", sizes, err)
	}
	var pool int64
	for _, kb := range sizes {
		pool += kb
		if kb > processMemoryKB {
			t.Errorf("a Node renderer holds %d MB after warm-up, budget %d MB", kb>>10, processMemoryKB>>10)
		}
	}
	if pool > poolMemoryKB {
		t.Errorf("the pool holds %d MB after warm-up, budget %d MB", pool>>10, poolMemoryKB>>10)
	}
	if p95 > renderP95Budget {
		t.Errorf("render p95 %s, budget %s", p95, renderP95Budget)
	}
	t.Logf("200-block page: p50 %s, p95 %s over %d renders; renderer memory %v KB (budgets: p95 %s, %d MB each, %d MB for the pool)",
		p50, p95, measuredRenders, sizes, renderP95Budget, processMemoryKB>>10, poolMemoryKB>>10)
}

// The stdio round trip of a 200 kB view, without rendering: the fixture answers at once. The plan's
// target is p95 1 ms, measured on a quiet machine without the race detector (0.36 ms). The Go job runs
// with -race on a shared runner, where the same round trip took 19 ms, so the gate is 40 ms: it
// catches a round trip that goes wrong by an order of magnitude, not a small drift.
func TestRoundTripBudget(t *testing.T) {
	e := startEngine(t, nil)
	v := render.View{Template: "entry", Locale: "en", Entry: &render.EntryView{Slug: "big", Fields: json.RawMessage(`{"text": "` + string(make([]byte, 0)) + bigText(200<<10) + `"}`)}}
	measure(t, e, v, warmupRenders)
	p95 := percentile(measure(t, e, v, measuredRenders), 0.95)
	if p95 > roundTripBudget {
		t.Errorf("a 200 kB round trip takes p95 %s, budget %s", p95, roundTripBudget)
	}
	t.Logf("200 kB view round trip: p95 %s", p95)
}

func bigText(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a' + byte(i%26)
	}
	return string(b)
}

// BenchmarkRenderLargePage is the same measurement for `go test -bench`.
func BenchmarkRenderLargePage(b *testing.B) {
	e := startDemo(b, func(c *Config) { c.Processes = DefaultProcesses })
	v := largePage(largePageSection)
	measure(b, e, v, warmupRenders)
	b.ResetTimer()
	for b.Loop() {
		if _, err := e.Render(b.Context(), v); err != nil {
			b.Fatal(err)
		}
	}
}
