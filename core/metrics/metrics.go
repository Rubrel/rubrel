// Package metrics counts what the server does and writes it in the text format of Prometheus (ADR 0101). It
// knows three kinds of numbers, which is what the server needs: counters, histograms, and numbers read when
// somebody asks.
//
// A label is one of a few words the code chooses: a route's pattern, a task's name, an outcome. Never what a
// visitor or a writer typed, nor a path, a host, an address or an identifier: each value is kept for the life of
// the process, and metrics are read by people who may not read the content.
package metrics

import (
	"bufio"
	"context"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Registry holds the metrics of a server. The zero value is ready; it is safe for concurrent use.
type Registry struct {
	mu         sync.Mutex
	families   []*family
	collectors []func(context.Context, *Sink)
}

// family is one metric and its series, one for each combination of label values met so far.
type family struct {
	name, help string
	labels     []string
	buckets    []float64 // nil for a counter

	mu     sync.Mutex
	series map[string]*series
}

type series struct {
	labels string  // written once: a="x",b="y"
	sum    float64 // the value of a counter
	count  uint64
	counts []uint64 // of each bucket, not cumulated
}

// Counter only goes up.
type Counter struct{ f *family }

// Histogram counts values by size, such as durations.
type Histogram struct{ f *family }

// Counter declares a counter. Its name ends in _total.
func (r *Registry) Counter(name, help string, labels ...string) Counter {
	return Counter{r.add(&family{name: name, help: help, labels: labels})}
}

// Histogram declares a histogram with the upper bounds of its buckets, in increasing order.
func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) Histogram {
	return Histogram{r.add(&family{name: name, help: help, labels: labels, buckets: buckets})}
}

// Collect adds a function that is asked for its numbers each time the metrics are read.
func (r *Registry) Collect(read func(context.Context, *Sink)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.collectors = append(r.collectors, read)
}

func (r *Registry) add(f *family) *family {
	f.series = map[string]*series{}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.families = append(r.families, f)
	return f
}

// Add adds n to the series with these label values, in the order the labels were declared.
func (c Counter) Add(n float64, values ...string) {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	c.f.get(values).sum += n
}

// Observe records a value in the series with these label values.
func (h Histogram) Observe(v float64, values ...string) {
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	s := h.f.get(values)
	s.sum += v
	s.count++
	if i, _ := slices.BinarySearch(h.f.buckets, v); i < len(s.counts) {
		s.counts[i]++
	}
}

// get returns a series; the caller holds the lock.
func (f *family) get(values []string) *series {
	key := strings.Join(values, "\xff")
	s, ok := f.series[key]
	if !ok {
		s = &series{labels: pairs(f.labels, values), counts: make([]uint64, len(f.buckets))}
		f.series[key] = s
	}
	return s
}

// Sink takes the numbers of a Collect function.
type Sink struct {
	w        *bufio.Writer
	declared map[string]bool
}

// Gauge writes a number that goes up and down. Labels are names and values in turn; the samples of one name
// are written one after the other.
func (s *Sink) Gauge(name, help string, value float64, labels ...string) {
	s.sample("gauge", name, help, value, labels)
}

// Counter writes a number that only goes up, counted elsewhere.
func (s *Sink) Counter(name, help string, value float64, labels ...string) {
	s.sample("counter", name, help, value, labels)
}

func (s *Sink) sample(kind, name, help string, value float64, labels []string) {
	if !s.declared[name] {
		s.declared[name] = true
		s.head(kind, name, help)
	}
	var names, values []string
	for i := 0; i+1 < len(labels); i += 2 {
		names, values = append(names, labels[i]), append(values, labels[i+1])
	}
	s.line(name, pairs(names, values), number(value))
}

func (s *Sink) head(kind, name, help string) {
	for _, part := range []string{"# HELP ", name, " ", help, "\n# TYPE ", name, " ", kind, "\n"} {
		_, _ = s.w.WriteString(part) // a bufio.Writer keeps its first error for Flush
	}
}

func (s *Sink) line(name, labels, value string) {
	if labels != "" {
		labels = "{" + labels + "}"
	}
	_, _ = s.w.WriteString(name + labels + " " + value + "\n")
}

// Write writes every metric.
func (r *Registry) Write(ctx context.Context, w io.Writer) error {
	r.mu.Lock()
	families, collectors := slices.Clone(r.families), slices.Clone(r.collectors)
	r.mu.Unlock()
	s := &Sink{w: bufio.NewWriter(w), declared: map[string]bool{}}
	for _, f := range families {
		f.write(s)
	}
	for _, read := range collectors {
		read(ctx, s)
	}
	return s.w.Flush()
}

func (f *family) write(s *Sink) {
	kind := "counter"
	if f.buckets != nil {
		kind = "histogram"
	}
	s.head(kind, f.name, f.help)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range f.sorted() {
		if f.buckets == nil {
			s.line(f.name, x.labels, number(x.sum))
			continue
		}
		var total uint64
		for i, bound := range f.buckets {
			total += x.counts[i]
			s.line(f.name+"_bucket", join(x.labels, `le="`+number(bound)+`"`), strconv.FormatUint(total, 10))
		}
		s.line(f.name+"_bucket", join(x.labels, `le="+Inf"`), strconv.FormatUint(x.count, 10))
		s.line(f.name+"_sum", x.labels, number(x.sum))
		s.line(f.name+"_count", x.labels, strconv.FormatUint(x.count, 10))
	}
}

func (f *family) sorted() []*series {
	out := make([]*series, 0, len(f.series))
	for _, s := range f.series {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *series) int { return strings.Compare(a.labels, b.labels) })
	return out
}

var escaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// pairs writes labels as the format wants them, without the braces.
func pairs(names, values []string) string {
	out := ""
	for i, name := range names {
		out = join(out, name+`="`+escaper.Replace(values[i])+`"`)
	}
	return out
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "," + b
}

func number(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
