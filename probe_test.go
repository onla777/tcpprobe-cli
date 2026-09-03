package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseTarget(t *testing.T) {
	cases := []struct {
		line string
		want Target
	}{
		{"hooks.internal", Target{Host: "hooks.internal", Port: "443", Raw: "hooks.internal"}},
		{"api.staging:8443", Target{Host: "api.staging", Port: "8443", Raw: "api.staging:8443"}},
		{"[::1]:9000", Target{Host: "::1", Port: "9000", Raw: "[::1]:9000"}},
	}
	for _, tc := range cases {
		got, err := ParseTarget(tc.line, defaultPort)
		if err != nil {
			t.Fatalf("ParseTarget(%q): %v", tc.line, err)
		}
		if got != tc.want {
			t.Fatalf("ParseTarget(%q) = %+v, want %+v", tc.line, got, tc.want)
		}
	}
}

func TestParseTargetRejectsBadPort(t *testing.T) {
	if _, err := ParseTarget("hooks.internal:notaport", defaultPort); err == nil {
		t.Fatal("expected error for unknown port name")
	}
}

func TestLoadTargetsSkipsComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "targets.txt")
	content := "# webhook receivers\nhooks.internal\n\napi.staging:8443\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	targets, problems, err := LoadTargets(path, defaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if len(targets) != 2 {
		t.Fatalf("got %d targets, want 2", len(targets))
	}
	if targets[1].Port != "8443" {
		t.Fatalf("explicit port lost: %+v", targets[1])
	}
}

func TestProberRunKeepsOrder(t *testing.T) {
	targets := []Target{
		{Host: "127.0.0.1", Port: "1", Raw: "127.0.0.1:1"},
		{Host: "127.0.0.1", Port: "2", Raw: "127.0.0.1:2"},
		{Host: "127.0.0.1", Port: "3", Raw: "127.0.0.1:3"},
	}
	prober := Prober{Workers: 3, Timeout: time.Second, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "127.0.0.1:2" {
			return nil, errors.New("connection refused")
		}
		client, server := net.Pipe()
		server.Close()
		return client, nil
	}}
	results := prober.Run(context.Background(), targets)
	if len(results) != len(targets) {
		t.Fatalf("got %d results, want %d", len(results), len(targets))
	}
	if !results[0].OK() || results[1].OK() || !results[2].OK() {
		t.Fatalf("unexpected statuses: %+v", results)
	}
	if results[1].Err == nil || results[1].Target.Port != "2" {
		t.Fatalf("failure lost its target: %+v", results[1])
	}
}

func TestSummarizePercentiles(t *testing.T) {
	results := []Result{
		{Latency: 10 * time.Millisecond},
		{Latency: 30 * time.Millisecond},
		{Latency: 20 * time.Millisecond},
		{Err: errors.New("timeout")},
	}
	summary := Summarize(results)
	if summary.OK != 3 || summary.Failed != 1 {
		t.Fatalf("counts = %d/%d, want 3/1", summary.OK, summary.Failed)
	}
	if summary.Min != 10*time.Millisecond || summary.Max != 30*time.Millisecond {
		t.Fatalf("min/max = %s/%s", summary.Min, summary.Max)
	}
	if summary.P50 != 20*time.Millisecond || summary.P95 != 30*time.Millisecond {
		t.Fatalf("p50/p95 = %s/%s", summary.P50, summary.P95)
	}
}

func TestRunRejectsMissingTargets(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--workers", "2"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}
