# net-tasks

Blood's `GreenTasks` against Go on one TCP protocol, for [issue #5](https://github.com/pkieltyka/blood/issues/5).
Opt-in, Linux x86-64: the packages are not workspace members and no CI job runs them.

| Path | What it is |
|---|---|
| `pool/handler.blood` | The connection handler of every Blood server here |
| `server.blood` | The Blood server: `Net.serve` (`green`) or `Net.serve_each` (`green-each`, `pool`) |
| `../scheduler-eval/go/netserver` | The Go server: `net.TCPListener`, one goroutine per connection |
| `client.blood`, `hist.blood` | The load client |
| `run.blood` | Starts a server, loads it, reads `/proc`, prints one line per point |
| `pool/main.blood` | An echo server on a hand-written accept loop. It also builds with the `std` from before `GreenTasks` |
| `http/` | HTTP/1.1 servers comparing `GreenTasks`, `PoolTasks`, `http.serve` (`io_uring`), and Go (`../scheduler-eval/go/httpserver`, `../scheduler-eval/go/httpclient`) |

## Protocol

A request is 32 bytes: the kind (byte 0), the chunk size (`u32`, little endian, at 4), a number
(`u64`, little endian, at 8) and 16 free bytes. A connection has at most one request on its way.

| Kind | Reply |
|---|---|
| 0, echo | The same 32 bytes |
| 1, wait | The same 32 bytes after that many milliseconds |
| 2, download | That many bytes in writes of the chunk size. Byte `o` is `(o * 131) & 255` |
| 3, record | That many more bytes follow the 32, at most 65,536. The reply is all of them in one write |

Both servers listen on 127.0.0.1 only, with a backlog of 4096, `TCP_NODELAY`, no keepalive and no
timeouts. Go keeps the runtime's defaults for the garbage collector, stacks and preemption.

## Servers and loads

One-core servers run on CPU 2. The fixed-width multi-core servers (`green2`, `green4`, `green8`,
`go2`, `go4`, `go8`) run on the first N of CPUs 0 to 7, one thread of each core. `go` and `pool` may
use CPUs 0 to 7 and 16 to 23, eight cores with two threads each. The client's workers have CPUs 8 to
15 to themselves. The numbers fit a machine with 16 cores in this order; see the constants in
`run.blood`.

| Server | |
|---|---|
| `green` | `GreenTasks` with `Net.serve`, one core (`BLOOD_THREADS=1`) |
| `green-each` | `GreenTasks` with `Net.serve_each`, one core (`BLOOD_THREADS=1`) |
| `green2`, `green4`, `green8` | `GreenTasks` with `Net.serve`, `BLOOD_THREADS=N` on the first N of CPUs 0 to 7 |
| `go1` | Go with `GOMAXPROCS=1`, one core |
| `go2`, `go4`, `go8` | Go with `GOMAXPROCS=N` on the first N of CPUs 0 to 7 |
| `go` | Go with its default, eight cores (16 hardware threads) |
| `pool` | `PoolTasks` with `Net.serve_each`, eight cores. It holds about 250 connections, so only `echo-104` and `short` fit |
| `pool-before`, `pool-now` | `pool/main.blood` on one core, built with the `std` before and after |

| Load | |
|---|---|
| `wait-open` | 10,000 connections, each sends the next 100 ms request when the last is answered. The first requests are spread over 100 ms |
| `wait-50k` | 10,000 connections, 50,000 requests of 100 ms per second on a fixed schedule. Any rate in thousands works: `wait-60k` |
| `wait-50k-few` | The same rate over 7,500 connections |
| `wait-50k-sib`, `wait-open-sib` | As `wait-50k` or `wait-open`, and from 2 s into the window 1.5 s of memory-heavy work on the second thread of a one-core server's core |
| `echo-104`, `echo-1000`, `echo-64` | Echoes without a pause on that many connections |
| `record-100` | 80-byte echoes without a pause on 100 connections. The server reads a header of 32 bytes, then the body, and answers in one send |
| `short` | 2,500 connections per second, one echo each. The client closes first |
| `new` | `echo-1000`, and one second into the window 1,000 new clients, as fast as one client thread can open them |
| `quiet` | 1,000 connections, 5,000 echoes per second in total on a fixed schedule |
| `down` | One connection that reads downloads of 256 MiB in chunks of 64 KiB without a pause |
| `mixed` | `quiet` and `down` together |

## Build

With one `blood` for all four, `BLOOD_STD_STORE=0`, in an empty directory for each `std`:

```sh
git archive STD_REV std | tar -x; git archive BENCH_REV bench/net-tasks | tar -x
echo 'Workspace { members: ["std", "bench/net-tasks", "bench/net-tasks/pool"] }' > workspace.blood
blood load --stage-only .
blood --frozen build --release bench.net.main -o BIN_DIR/net-tasks-bench
blood --frozen build --release bench.netpool.main -o BIN_DIR/pool-now
```

`pool-before` is `bench.netpool.main` too, with the `std` of 60c24dd17b52511a87640942ba29cc56fb86b732,
the upstream commit that `GreenTasks` sits on. There, delete the files directly in `bench/net-tasks` and
leave that package out of `workspace.blood`: `serve` and `serve_each` do not exist yet. The Go server, in
`bench/scheduler-eval/go`: `go build -o BIN_DIR/netserver ./netserver`.

## Run

```sh
net-tasks-bench run BIN_DIR FIRST_PORT WARM_S WINDOW_S green:echo-104 go1:echo-104 ...
```

`BIN_DIR` holds `net-tasks-bench`, `netserver`, `pool-before` and `pool-now`. Raise `ulimit -n` to at
least 65536 before running 10,000-connection loads (`wait-open`, `wait-50k`). Each point gets a
fresh server and its own port. The runner keeps all points together below 100,000 new connections
in any 120 seconds. The exit status is 1 if a reply was wrong or missing.

## Reading a line

- `rps`: verified replies per second. Without a schedule they are counted when they arrive in the
  window. On a fixed schedule every request that was due in the window counts, also when its reply came
  up to 10 s later: that shows that nothing was lost, not that the server kept up. `delay_*` shows that.
- `delay_*`: microseconds from when a request was due to its verified reply, less the 100 ms of a
  wait. On a fixed schedule a late client or server makes the delay longer, never the count smaller.
  Without a schedule each connection waits for its reply before it sends again, so the delay shows
  queueing at full load.
- `lag_*`: how late the client sent requests that were free to go. Large values mean a disturbed client.
- `owed_*`: the same for requests that had to wait for a late reply to the connection's last one.
- `serve_*`: from when a request was really sent to its reply, less the 100 ms of a wait. `delay_*`
  also holds what an earlier late reply on the connection cost.
- `first_*`: from the start of the burst to a new client's reply. `own_*`: from its own connect.
- `user_us_each`: the server's user time per reply. The kernel splits user and system time by clock ticks, so
  it is only a rough guide.
- `cpu_pct`: the server's own CPU time. It leaves out the network's soft interrupts. `core_pct`
  counts everything on the server's CPUs, other programs too, so use it only for a quiet one-core server.
  It is reliable at full load only: below that it has read less than `cpu_pct`, which cannot be.
- `client_idle_pct`: the part of the window in which the busiest worker had nothing to do. Near 0,
  the client is the limit and not the server, and `rps` is a lower bound. `down_client_cpu_pct` says
  the same for the download when it is near 100.
- `sibling_pct`, `foreign_pct`: work of other programs on the second threads of the server's cores
  (when not used by the server), and on all CPUs the point does not use.
- `held_up_us`: time in which the server's threads were ready but had no CPU, summed over the threads.
- `client_gap_us`: the longest time from one look of a client worker at its sockets to the next.
- `late_n`: how many requests on a schedule were answered more than 2 ms late. `late_ms`: the stretches
  of the window in which they were due, as `from-to:count`, up to 50 ms apart counting as one.
- `window_at_ns`: the start of the window on the monotonic clock.
