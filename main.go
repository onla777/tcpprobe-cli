package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

const defaultPort = "443"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tcpprobe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	workers := fs.Int("workers", 8, "number of concurrent dial workers")
	timeout := fs.Duration("timeout", 2*time.Second, "per-target dial timeout")
	port := fs.String("port", defaultPort, "default port for targets without one")
	format := fs.String("format", "table", "output format: table or json")
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		return 2
	}
	if *workers < 1 {
		fmt.Fprintln(stderr, "workers must be at least 1")
		return 2
	}
	if *format != "table" && *format != "json" {
		fmt.Fprintf(stderr, "unknown format %q\n", *format)
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: tcpprobe [flags] targets.txt")
		return 2
	}

	targets, problems, err := LoadTargets(fs.Arg(0), *port)
	if err != nil {
		fmt.Fprintf(stderr, "read targets: %v\n", err)
		return 1
	}
	for _, problem := range problems {
		fmt.Fprintf(stderr, "skip: %v\n", problem)
	}
	if len(targets) == 0 {
		fmt.Fprintln(stderr, "no targets to probe")
		return 1
	}

	prober := Prober{Workers: *workers, Timeout: *timeout}
	results := prober.Run(context.Background(), targets)
	summary := Summarize(results)

	if *format == "json" {
		err = writeJSON(stdout, results, summary)
	} else {
		err = writeTable(stdout, results, summary)
	}
	if err != nil {
		fmt.Fprintf(stderr, "write output: %v\n", err)
		return 1
	}
	if summary.Failed > 0 {
		return 1
	}
	return 0
}

func writeTable(w io.Writer, results []Result, summary Summary) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TARGET\tLATENCY\tSTATUS")
	for _, result := range results {
		status := "ok"
		if !result.OK() {
			status = "fail"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", result.Target.Raw, result.Latency.Round(time.Microsecond), status)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(w, "ok=%d fail=%d min=%s p50=%s p95=%s max=%s\n",
		summary.OK, summary.Failed, summary.Min, summary.P50, summary.P95, summary.Max)
	return nil
}

type jsonReport struct {
	Summary Summary      `json:"summary"`
	Results []jsonResult `json:"results"`
}

type jsonResult struct {
	Target  string `json:"target"`
	Latency string `json:"latency"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

func writeJSON(w io.Writer, results []Result, summary Summary) error {
	report := jsonReport{Summary: summary}
	for _, result := range results {
		item := jsonResult{
			Target:  result.Target.Raw,
			Latency: result.Latency.Round(time.Microsecond).String(),
			OK:      result.OK(),
		}
		if result.Err != nil {
			item.Error = result.Err.Error()
		}
		report.Results = append(report.Results, item)
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

// valueFlags lists the flags that consume the following argument.
var valueFlags = map[string]bool{
	"workers": true,
	"timeout": true,
	"port":    true,
	"format":  true,
}

// normalizeArgs moves positional arguments to the end so the flag package
// accepts commands such as `tcpprobe targets.txt --workers 16`.
func normalizeArgs(args []string) []string {
	flags := make([]string, 0, len(args))
	positional := make([]string, 0, 1)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") || !valueFlags[name] || i+1 >= len(args) {
			continue
		}
		i++
		flags = append(flags, args[i])
	}
	return append(flags, positional...)
}
