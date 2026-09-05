# tcpprobe-cli

TCP connect latency probe for a list of hosts, driven by a bounded worker pool.
Useful for quick reachability checks across service inventories and webhook
endpoints before a deploy.

## Behaviour

- one target per line, `host` or `host:port`; blank lines and `#` comments are skipped
- bare hosts fall back to `--port` (default 443)
- workers dial concurrently; results are printed in file order
- each dial is bounded by `--timeout` (default 2s)
- `--format json` emits the same data as a machine-readable report
- exit code 1 when any dial fails, 2 on flag or usage errors

## Usage

```sh
go build -o tcpprobe .
./tcpprobe targets.txt --workers 16
./tcpprobe --format json --timeout 500ms targets.txt
```

targets.txt:

```text
# webhook receivers
hooks.internal:443
api.staging:8443
10.0.4.11
```

Output:

```text
TARGET              LATENCY   STATUS
hooks.internal:443  12.4ms    ok
api.staging:8443    48.9ms    ok
10.0.4.11           2.1ms     fail
ok=2 fail=1 min=2.1ms p50=12.4ms p95=48.9ms max=48.9ms
```

## Caveats

- timing covers DNS resolution and the TCP handshake, not TLS or request latency
- failed dials record elapsed time in the table but are excluded from percentiles
- no retries and no per-target overrides; rerun for a second sample

## Tests

```sh
go test ./...
```

Source: https://github.com/onla777/tcpprobe-cli
