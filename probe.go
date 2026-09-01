package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Target is one host/port pair read from the targets file.
type Target struct {
	Host string
	Port string
	Raw  string
}

// Address returns the dialable host:port form of the target.
func (t Target) Address() string {
	return net.JoinHostPort(t.Host, t.Port)
}

// ErrSkipTarget marks lines that carry no probe target.
var ErrSkipTarget = errors.New("skipped target line")

// ParseTarget converts one line into a Target, applying defaultPort when the
// line has no explicit port.
func ParseTarget(line, defaultPort string) (Target, error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return Target{}, ErrSkipTarget
	}
	host, port := trimmed, defaultPort
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		host, port = h, p
	} else if strings.Count(trimmed, ":") == 1 {
		host, port, _ = strings.Cut(trimmed, ":")
	}
	if host == "" {
		return Target{}, fmt.Errorf("missing host in %q", trimmed)
	}
	if port == "" {
		port = defaultPort
	}
	if _, err := net.LookupPort("tcp", port); err != nil {
		return Target{}, fmt.Errorf("bad port %q: %w", port, err)
	}
	return Target{Host: host, Port: port, Raw: trimmed}, nil
}

// LoadTargets reads the targets file, returning parsed entries plus per-line
// problems. A non-nil error means the file itself could not be read.
func LoadTargets(path, defaultPort string) ([]Target, []error, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	var targets []Target
	var problems []error
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		target, err := ParseTarget(scanner.Text(), defaultPort)
		if errors.Is(err, ErrSkipTarget) {
			continue
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("line %d: %w", line, err))
			continue
		}
		targets = append(targets, target)
	}
	if err := scanner.Err(); err != nil {
		return nil, problems, err
	}
	return targets, problems, nil
}

// Result captures the outcome of one dial attempt.
type Result struct {
	Target  Target
	Latency time.Duration
	Err     error
}

// OK reports whether the dial completed.
func (r Result) OK() bool { return r.Err == nil }

// Prober dials targets with a bounded worker pool.
type Prober struct {
	Workers int
	Timeout time.Duration
	Dial    func(ctx context.Context, network, address string) (net.Conn, error)
}

// Run probes every target and returns results in input order.
func (p Prober) Run(ctx context.Context, targets []Target) []Result {
	workers := p.Workers
	if workers < 1 {
		workers = 1
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	dial := p.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}

	jobs := make(chan int)
	results := make([]Result, len(targets))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results[idx] = probeOne(ctx, dial, targets[idx], timeout)
			}
		}()
	}
	for i := range targets {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

func probeOne(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), target Target, timeout time.Duration) Result {
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	conn, err := dial(dialCtx, "tcp", target.Address())
	latency := time.Since(start)
	if err != nil {
		return Result{Target: target, Latency: latency, Err: err}
	}
	_ = conn.Close()
	return Result{Target: target, Latency: latency}
}

// Summary aggregates a result set.
type Summary struct {
	OK     int
	Failed int
	Min    time.Duration
	P50    time.Duration
	P95    time.Duration
	Max    time.Duration
}

// Summarize counts successes and computes percentiles over successful dials.
func Summarize(results []Result) Summary {
	var summary Summary
	latencies := make([]time.Duration, 0, len(results))
	for _, result := range results {
		if !result.OK() {
			summary.Failed++
			continue
		}
		summary.OK++
		latencies = append(latencies, result.Latency)
	}
	if len(latencies) == 0 {
		return summary
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	summary.Min = latencies[0]
	summary.Max = latencies[len(latencies)-1]
	summary.P50 = percentile(latencies, 0.50)
	summary.P95 = percentile(latencies, 0.95)
	return summary
}

func percentile(sorted []time.Duration, q float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
