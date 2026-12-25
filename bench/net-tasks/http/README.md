# HTTP/1.1 benchmark: `PoolTasks` vs `GreenTasks` vs `http.serve` vs Go

Opt-in, Linux x86-64: not a workspace member and not run by CI. Results are in
[../results.md](../results.md#http-pooltasks-vs-greentasks-vs-httpserve-vs-go).

| Path | What it is |
|---|---|
| `src/shared.blood` | Shared `http.App` (`Hello`) and `serve_conn` loop from `pkg/http/README.md` |
| `src/green_main.blood` | `Net.serve` under `std.tasks.GreenTasks` |
| `src/pool_main.blood` | `Net.serve` under `std.tasks.PoolTasks` (identical to `green_main.blood` except `provide`) |
| `src/serve_main.blood` | Stock single-loop `http.serve_with` (`io_uring` on Linux, `max_conns: 12_000`) |
| `../../scheduler-eval/go/httpserver` | Go `net/http` server returning the same `GET /` response |
| `../../scheduler-eval/go/httpclient` | Load client (`keepalive` and `waiting` modes, response verification, `/proc` CPU/RSS/thread sampling) |

## Build

With `BLOOD_STD_STORE=0`, in an empty staging directory (`REPO` is a checkout of this branch):

```sh
git -C REPO archive HEAD std pkg/html pkg/schedule pkg/tls pkg/verify pkg/http bench/net-tasks/http | tar -x
cat > workspace.blood <<'EOF'
Workspace {
    members: [
        "std",
        "pkg/html",
        "pkg/schedule",
        "pkg/tls",
        "pkg/tls/io",
        "pkg/verify",
        "pkg/http",
        "bench/net-tasks/http",
    ]
}
EOF
BLOOD_STD_STORE=0 blood load --stage-only .
BLOOD_STD_STORE=0 blood --frozen build --release http_bench.green.main -o BIN_DIR/http-green
BLOOD_STD_STORE=0 blood --frozen build --release http_bench.pool.main  -o BIN_DIR/http-pool
BLOOD_STD_STORE=0 blood --frozen build --release http_bench.serve.main -o BIN_DIR/http-serve
```

Build the Go server and load client from `bench/scheduler-eval/go`:

```sh
go build -o BIN_DIR/http-go     ./httpserver
go build -o BIN_DIR/http-client ./httpclient
```

## Run

Raise `ulimit -n` to at least 65536 before running 10,000-connection loads. Pin the server to
physical cores with their SMT sibling threads left empty, and pin the client to separate cores
(example below for a 16-core / 32-thread host where `0-7` and `16-23` are sibling pairs):

```sh
# 1-core servers (CPU 2, sibling CPU 18 idle)
BLOOD_THREADS=1    taskset -c 2 BIN_DIR/http-green 41000
                   taskset -c 2 BIN_DIR/http-pool  41000
BLOOD_THREADS=4096 taskset -c 2 BIN_DIR/http-pool  41000
                   taskset -c 2 BIN_DIR/http-serve 41000
GOMAXPROCS=1       taskset -c 2 BIN_DIR/http-go    41000

# 4-core (CPUs 0-3, siblings 16-19 idle) and 8-core (CPUs 0-7, siblings 16-23 idle)
BLOOD_THREADS=4    taskset -c 0-3 BIN_DIR/http-green 41000
BLOOD_THREADS=8    taskset -c 0-7 BIN_DIR/http-green 41000
                   taskset -c 0-3 BIN_DIR/http-pool  41000
                   taskset -c 0-7 BIN_DIR/http-pool  41000
BLOOD_THREADS=4096 taskset -c 0-7 BIN_DIR/http-pool  41000
GOMAXPROCS=4       taskset -c 0-3 BIN_DIR/http-go    41000
GOMAXPROCS=8       taskset -c 0-7 BIN_DIR/http-go    41000

# Client on CPUs 8-15,24-31 (pass the server PID and CPU masks for exact in-window accounting)
GOMAXPROCS=16 taskset -c 8-15,24-31 BIN_DIR/http-client \
  -mode=keepalive -addr=127.0.0.1:41000 -conns=64 -warm=3 -win=10 \
  -server-pid="$SRV_PID" -srv-cpus=2 -sib-cpus=18 -cli-cpus=8-15,24-31

GOMAXPROCS=16 taskset -c 8-15,24-31 BIN_DIR/http-client \
  -mode=waiting -addr=127.0.0.1:41000 -conns=1000 -win=10 -handshake=4 \
  -server-pid="$SRV_PID" -srv-cpus=2 -sib-cpus=18 -cli-cpus=8-15,24-31

GOMAXPROCS=16 taskset -c 8-15,24-31 BIN_DIR/http-client \
  -mode=waiting -addr=127.0.0.1:41000 -conns=10000 -win=10 -handshake=5 \
  -server-pid="$SRV_PID" -srv-cpus=2 -sib-cpus=18 -cli-cpus=8-15,24-31
```
