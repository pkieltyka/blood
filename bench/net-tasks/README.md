# net-tasks

Blood's `GreenTasks` against Go on one TCP protocol, for [issue #5](https://github.com/pkieltyka/blood/issues/5).
Opt-in, Linux x86-64: the packages are not workspace members and no CI job runs them.

| Path | What it is |
|---|---|
| `pool/handler.blood` | The connection handler of every Blood server here |
| `server.blood` | The Blood server: `Net.serve_each`, under `GreenTasks` or `PoolTasks` |
| `../scheduler-eval/go/netserver` | The Go server: `net.TCPListener`, one goroutine per connection |
| `client.blood`, `hist.blood` | The load client |
| `run.blood` | Starts a server, loads it, reads `/proc`, prints one line per point |
| `pool/main.blood` | An echo server on a hand-written accept loop. It also builds with the `std` from before `GreenTasks` |

## Protocol

A request is 32 bytes: the kind (byte 0), the chunk size (`u32`, little endian, at 4), a number
(`u64`, little endian, at 8) and 16 free bytes. A connection has at most one request on its way.

| Kind | Reply |
|---|---|
| 0, echo | The same 32 bytes |
| 1, wait | The same 32 bytes after that many milliseconds |
| 2, download | That many bytes in writes of the chunk size. Byte `o` is `(o * 131) & 255` |

Both servers listen on 127.0.0.1 only, with a backlog of 4096, `TCP_NODELAY`, no keepalive and no
timeouts. Go keeps the runtime's defaults for the garbage collector, stacks and preemption.

## Servers and loads

One-core servers run on CPU 2. The others may use CPUs 0 to 7 and 16 to 23, eight cores with two
threads each. The client's workers have CPUs 8 to 15 to themselves. The numbers fit a machine with
16 cores in this order; see the constants in `run.blood`.

| Server | |
|---|---|
| `green` | `GreenTasks`, one core |
| `go1` | Go with `GOMAXPROCS=1`, one core |
| `go` | Go with its default, eight cores |
| `pool` | `PoolTasks`, eight cores. It holds about 250 connections, so only `echo-104` and `short` fit |
| `pool-before`, `pool-now` | `pool/main.blood` on one core, built with the `std` before and after |

| Load | |
|---|---|
| `wait-open` | 10,000 connections, each sends the next 100 ms request when the last is answered. The first requests are spread over 100 ms |
| `wait-50k` | 10,000 connections, 50,000 requests of 100 ms per second on a fixed schedule |
| `echo-104`, `echo-1000`, `echo-64` | Echoes without a pause on that many connections |
| `short` | 2,500 connections per second, one echo each. The client closes first |
| `new` | `echo-1000`, and 1,000 new clients at once one second into the window |
| `quiet` | 1,000 connections, 5,000 echoes per second in total on a fixed schedule |
| `down` | One connection that reads downloads of 256 MiB in chunks of 64 KiB without a pause |
| `mixed` | `quiet` and `down` together |

## Run

```sh
net-tasks-bench run BIN_DIR FIRST_PORT WARM_S WINDOW_S green:echo-104 go1:echo-104 ...
```

`BIN_DIR` holds `net-tasks-bench`, `netserver`, `pool-before` and `pool-now`. Each point gets a
fresh server and its own port. The runner keeps all points together below 100,000 new connections
in any 120 seconds. The exit status is 1 if a reply was wrong or missing.

## Reading a line

- `rps`: verified replies per second in the window.
- `delay_*`: microseconds from when a request was due to its verified reply, less the 100 ms of a
  wait. On a fixed schedule a late client or server makes the delay longer, never the count smaller.
- `lag_*`: how late the client sent requests that were free to go. Large values mean a disturbed client.
- `first_*`: from the start of the burst to a new client's reply. `own_*`: from its own connect.
- `cpu_pct`: the server's own CPU time. It leaves out the network's soft interrupts. `core_pct`
  counts everything on the server's CPUs, other programs too, so use it only for a quiet one-core server.
- `client_idle_pct`: the part of the window in which the busiest worker had nothing to do. Near 0,
  the client is the limit and not the server.
- `sibling_pct`, `foreign_pct`, `held_up_pct`: work of other programs on the second thread of the
  server's core, on all CPUs the point does not use, and time in which a server thread waited for a CPU.
