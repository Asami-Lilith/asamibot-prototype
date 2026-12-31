// Package metrics is a tiny lock-light Prometheus-text registry.
package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	mu       sync.Mutex
	counters = map[string]*CounterVec{}
	hists    = map[string]*HistogramVec{}
	gauges   = map[string]*Gauge{}
)

type Counter struct{ v atomic.Int64 }

func (c *Counter) Inc()         { c.v.Add(1) }
func (c *Counter) Add(n int64)  { c.v.Add(n) }
func (c *Counter) Value() int64 { return c.v.Load() }

type Gauge struct{ v atomic.Int64 }

func (g *Gauge) Set(n int64)  { g.v.Store(n) }
func (g *Gauge) Add(n int64)  { g.v.Add(n) }
func (g *Gauge) Value() int64 { return g.v.Load() }

// CounterVec has a tiny label set. Creating a series is rare; Inc is atomic.
type CounterVec struct {
	mu     sync.RWMutex
	labels []string
	series map[string]*Counter
}

func labelKey(vals []string) string { return strings.Join(vals, "\x00") }

func (v *CounterVec) With(vals ...string) *Counter {
	if len(vals) != len(v.labels) {
		vals = append(append([]string{}, vals...), make([]string, len(v.labels)-len(vals))...)
		vals = vals[:len(v.labels)]
	}
	k := labelKey(vals)
	v.mu.RLock()
	c := v.series[k]
	v.mu.RUnlock()
	if c != nil {
		return c
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if c = v.series[k]; c != nil {
		return c
	}
	c = &Counter{}
	v.series[k] = c
	return c
}

func (v *CounterVec) Inc(vals ...string)          { v.With(vals...).Inc() }
func (v *CounterVec) Add(n int64, vals ...string) { v.With(vals...).Add(n) }

// Histogram uses fixed, latency-friendly buckets in seconds.
var defaultBuckets = []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60}

type histSeries struct {
	mu     sync.Mutex
	counts []uint64
	sum    float64
	total  uint64
}

func (h *histSeries) observe(sec float64) {
	for i, b := range defaultBuckets {
		if sec <= b {
			atomic.AddUint64(&h.counts[i], 1)
		}
	}
	h.mu.Lock()
	h.sum += sec
	h.total++
	h.mu.Unlock()
}

type HistogramVec struct {
	mu     sync.RWMutex
	labels []string
	series map[string]*histSeries
}

func (v *HistogramVec) With(vals ...string) *histSeries {
	if len(vals) != len(v.labels) {
		vals = append(append([]string{}, vals...), make([]string, len(v.labels)-len(vals))...)
		vals = vals[:len(v.labels)]
	}
	k := labelKey(vals)
	v.mu.RLock()
	h := v.series[k]
	v.mu.RUnlock()
	if h != nil {
		return h
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if h = v.series[k]; h != nil {
		return h
	}
	h = &histSeries{counts: make([]uint64, len(defaultBuckets))}
	v.series[k] = h
	return h
}

func (v *HistogramVec) Observe(sec float64, vals ...string) { v.With(vals...).observe(sec) }

// CounterVec returns (creating if needed) a registered counter vector.
func CounterVecNamed(name string, labels ...string) *CounterVec {
	mu.Lock()
	defer mu.Unlock()
	if v, ok := counters[name]; ok {
		return v
	}
	v := &CounterVec{labels: labels, series: map[string]*Counter{}}
	counters[name] = v
	return v
}

func HistogramNamed(name string, labels ...string) *HistogramVec {
	mu.Lock()
	defer mu.Unlock()
	if v, ok := hists[name]; ok {
		return v
	}
	v := &HistogramVec{labels: labels, series: map[string]*histSeries{}}
	hists[name] = v
	return v
}

func GaugeNamed(name string) *Gauge {
	mu.Lock()
	defer mu.Unlock()
	if g, ok := gauges[name]; ok {
		return g
	}
	g := &Gauge{}
	gauges[name] = g
	return g
}

func counterNamed(name string) *Counter {
	mu.Lock()
	defer mu.Unlock()
	if g, ok := gauges[name]; ok {
		return (*Counter)(g)
	}
	g := &Gauge{}
	gauges[name] = g
	return (*Counter)(g)
}

func Inc(name string)          { counterNamed(name).Inc() }
func Add(name string, n int64) { counterNamed(name).Add(n) }

func observeNamed(name string, labels []string, vals []string, sec float64) {
	HistogramNamed(name, labels...).Observe(sec, vals...)
}

// Observe registers a histogram series with labels.
func Observe(name string, labels []string, vals []string, sec float64) {
	observeNamed(name, labels, vals, sec)
}

func escLabel(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// WritePrometheus renders the current registry.
func WritePrometheus(w *strings.Builder) {
	mu.Lock()
	cs := make([]string, 0, len(counters)+len(gauges))
	for k := range counters {
		cs = append(cs, k)
	}
	gs := make([]string, 0, len(gauges))
	for k := range gauges {
		gs = append(gs, k)
	}
	hs := make([]string, 0, len(hists))
	for k := range hists {
		hs = append(hs, k)
	}
	sort.Strings(cs)
	sort.Strings(gs)
	sort.Strings(hs)
	cvecs := make([]*CounterVec, len(cs))
	for i, k := range cs {
		cvecs[i] = counters[k]
	}
	ggs := make([]*Gauge, len(gs))
	for i, k := range gs {
		ggs[i] = gauges[k]
	}
	hvs := make([]*HistogramVec, len(hs))
	for i, k := range hs {
		hvs[i] = hists[k]
	}
	mu.Unlock()

	renderLabels := func(names, vals []string) string {
		if len(names) == 0 {
			return ""
		}
		parts := make([]string, len(names))
		for i := range names {
			parts[i] = fmt.Sprintf(`%s="%s"`, names[i], escLabel(vals[i]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	for i, name := range cs {
		v := cvecs[i]
		v.mu.RLock()
		keys := make([]string, 0, len(v.series))
		for k := range v.series {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			vals := strings.Split(k, "\x00")
			w.WriteString(fmt.Sprintf("%s%s %d\n", name, renderLabels(v.labels, vals), v.series[k].Value()))
		}
		v.mu.RUnlock()
	}
	for i, name := range gs {
		w.WriteString(fmt.Sprintf("%s %d\n", name, ggs[i].Value()))
	}
	for i, name := range hs {
		v := hvs[i]
		v.mu.RLock()
		keys := make([]string, 0, len(v.series))
		for k := range v.series {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			vals := strings.Split(k, "\x00")
			h := v.series[k]
			h.mu.Lock()
			sum := h.sum
			total := h.total
			counts := append([]uint64(nil), h.counts...)
			h.mu.Unlock()
			for j, b := range defaultBuckets {
				lbls := append(append([]string{}, vals...), fmt.Sprintf("%g", b))
				ln := append(append([]string{}, v.labels...), "le")
				w.WriteString(fmt.Sprintf("%s_bucket%s %d\n", name, renderLabels(ln, lbls), counts[j]))
			}
			lbls := append(append([]string{}, vals...), "+Inf")
			ln := append(append([]string{}, v.labels...), "le")
			w.WriteString(fmt.Sprintf("%s_bucket%s %d\n", name, renderLabels(ln, lbls), total))
			w.WriteString(fmt.Sprintf("%s_sum%s %g\n", name, renderLabels(v.labels, vals), sum))
			w.WriteString(fmt.Sprintf("%s_count%s %d\n", name, renderLabels(v.labels, vals), total))
		}
		v.mu.RUnlock()
	}
}

// Snapshot returns a compact JSON-friendly map for /metrics?format=json.
func Snapshot() map[string]int64 {
	mu.Lock()
	defer mu.Unlock()
	out := map[string]int64{}
	for name, v := range counters {
		v.mu.RLock()
		for k, c := range v.series {
			out[name+"{"+strings.ReplaceAll(k, "\x00", ",")+"}"] = c.Value()
		}
		v.mu.RUnlock()
	}
	for name, g := range gauges {
		out[name] = g.Value()
	}
	return out
}
