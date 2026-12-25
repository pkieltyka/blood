# Results, 2026-12-23

`GreenTasks` at 9ad74ebbcda5471bc273ba6bf6a392e081cd7573 against Go 1.27.4, for
[issue #5](https://github.com/pkieltyka/blood/issues/5). What each load does is in [README.md](README.md).

AMD Ryzen 9 7950X, Linux 7.3.9, `blood` 0.0.19 (#80086cc5) with `--release` and `BLOOD_STD_STORE=0`,
`go build` without flags. The runner of the planned runs is 34ee49660ca81fd7a9a0793ed49a35f9e27458a5;
the extra `wait-50k` runs used the one in this commit. Warm-up 3 s, window 10 s, a fresh server for
each point, points in random order. Medians, with the smallest and the largest run in brackets: five
runs for the one-core echo and `new` points, three for the others. Every reply was checked; none was
wrong or missing.

| Load | | GreenTasks, one core | Go, `GOMAXPROCS=1` | Go, eight cores |
|---|---|---|---|---|
| `echo-104` | thousand replies/s | 117 [116–119] | 157 [156–158] | 1,279 [1,091–1,281] * |
| `echo-1000` | thousand replies/s | 113 [111–117] | 154 [150–158] | 1,256 [1,204–1,367] * |
| `wait-open` | thousand replies/s | 75.6 [74.8–75.8] | 62.1 [61.8–62.4] | 99.3 [99.2–99.3] |
| | median, p99, p99.9 above 100 ms, ms | 31.7, 46.1, 49.4 | 60.6, 99.6, 103 | 0.65, 2.13, 3.44 |
| | peak memory, MiB | 50.0 | 40.6 | 42.9 |
| `wait-50k` | p99 above 100 ms, ms | 7.96 [1.27–38.3] | 0.34 [0.10–4.51] | 0.31 [0.24–0.37] |
| | p99.9 above 100 ms, ms | 11.8 [3.65–40.4] | 1.08 [1.07–13.6] | 1.05 [1.01–1.58] |
| | server CPU time per request, µs | 12.6 | 10.3 | 15.7 |
| `short` | server CPU time per connection, µs | 26.4 [26.4–27.6] | 28.0 [27.2–28.8] | 36.0 [35.6–37.6] |
| | p99, p99.9, ms | 0.05, 0.21 | 0.05, 0.36 | 0.06, 0.07 |
| `new` | last first reply, ms | 139 [129–145] | 34.7 [31.7–35.8] | 28.4 [24.5–34.6] |
| `quiet` | p99, ms | 0.05 [0.03–0.06] | 0.03 [0.03–0.04] | 0.03 [0.03–0.07] |
| `mixed` | p99 of the quiet clients, ms | 0.63 [0.60–0.67] | 24.2 [23.3–25.5] | 16.8 [16.4–17.0] |
| | download, MiB/s | 4,333 | 4,430 | 4,570 |
| `down` | download, MiB/s | 4,683 | 4,452 | 4,587 |

\* The client was the limit, so these are lower bounds.

`PoolTasks` on eight cores: `echo-104` 1,139 [1,088–1,157] thousand replies/s, a lower bound too;
`short` 28.8 µs per connection, p99 0.05 ms.

## All runs of `wait-50k` on one core

The three planned runs differed so much that more followed. p99 above 100 ms, in ms:

| Runs | GreenTasks | Go, `GOMAXPROCS=1` |
|---|---|---|
| Planned, three | 1.27, 7.96, 38.3 | 0.10, 0.34, 4.51 |
| Three pairs on a busy machine | 0.10, 0.77, 126 | 0.40, 0.47, 0.64 |
| Two pairs, a busy loop on the core's second thread for 1 s | 0.08, 3.97 | 0.58, 0.59 |
| Six pairs on a calm machine, median [range] | 0.08 [0.08–0.49] | 0.09 [0.07–0.17] |
| The same, p99.9 | 1.04 [0.36–1.55] | 1.05 [1.02–1.08] |
| One run with a 6 s window on a calm machine | 0.08 | |

In the run with 126 ms the server waited for a CPU for only 11 ms of 10 s, and the client sent requests that
were free to go at most 0.23 ms late. The core's second thread was 14 % busy. In the run with 38 ms it was 1 % busy.

**The cause is a small reserve, not work that the scheduler left lying.** Later runs kept a record in the
server every 5 ms (local, not in this repository). It shows:

- In a late stretch the server never slept, and no timer or event was passed over. Every request simply cost
  more: about 20 µs of the core instead of the 13.3 µs at full load on a calm machine. At 50,000/s there are
  20 µs for each request, so the queue grew for as long as that lasted.
- It can be produced on purpose. With `wait-50k-sib`, 1.5 s of memory-heavy work on the second thread of the
  server's core, both runs were late for requests due from 1.9 to 3.6 s, by up to 86 and 94 ms.
- That work takes a quarter of the capacity: 56,000 to 57,000 instead of 73,000 to 75,000 requests per second
  (`wait-open-sib`, three runs). With `wait-40k-sib` 3 requests of 400,000 were late (one run, p99 0.14 ms).
- Most late stretches that nobody caused lie where other programs used that second thread or the CPUs that
  share its cache. How each of these contributes was not measured apart.
- Go needs 10.6 µs of CPU per request in these runs and `GreenTasks` 13.0 to 13.2, so Go has more reserve. It is not immune: one
  of two runs at 60,000/s had a p99 of 10 ms, and one of two at 50,000/s 92 ms, when the second thread was busy
  for longer.

The run with 126 ms has no such record either. That its cause is the same is inferred from the later runs: it fits
the busy second thread.

The planned run with 38 ms stays unexplained: the second thread was only 1 % busy, and there is no record of
that run. Work in the shared cache could have caused it, but that was not tested on its own.

Pausing the server on purpose gave shorter stretches. After 30 ms (two runs each) the last late request was
due 0.33 to 0.34 s after the first with `GreenTasks` and 0.6 to 0.7 s with Go, after 100 ms (one run
each) 0.8 s and 1.3 s.

## An echo with a header and a body, before #23

`record-100`, one core, three runs each, in turn. The runs of a server differ by less than 1 %.

| | `GreenTasks` | Go, `GOMAXPROCS=1` |
|---|---|---|
| Echoes per second | 112,700 | 144,500 |
| CPU time per echo | 6.6 µs | 4.7 µs |
| User cycles per echo, from the CPU's counter, two runs | 3,810 and 3,900 | 2,790 and 2,820 |
| `epoll_ctl`, `getsockopt` and `fcntl` per wait | 2, 1 and 1 | none |

**Most of the difference is in the kernel.** The user time differs by about 1,050 cycles, 0.2 µs at 5 GHz. `user_us_each`
says 1.4 against 0.7 µs, but it comes from clock ticks, and the CPU's counter does not confirm it.

Where the user cycles of one echo go in `GreenTasks`, from a local program that is not in this repository:

| Part | User cycles |
|---|---|
| The wait for the socket, on top of a switch to another task | 2,600 to 2,680 |
| Two reads and a send with the data there | 1,090 to 1,240 |
| The switch to another task | 290 to 300 |
| The bytes themselves | 13 |

The parts were measured one by one and overlap a little, so they do not add up to the server's number.
The wait contains a failed read and the look at the socket's mode, 500 to 525 cycles, and then the timeout, two
`epoll_ctl` calls, one `epoll_wait` and the scheduler's own work. In the server up to 64 waits share an `epoll_wait`.

## After step A of #23: the registration stays between two waits

A wait that ended with an event no longer removes its `epoll` registration, so the next wait makes one `epoll_ctl`
call instead of two. Three rounds each on one core, before and after in turn, same base and benchmark, window 8 s,
for `wait-50k-sib` 10 s. Medians.

| Load | | Before | After | |
|---|---|---|---|---|
| `record-100` | echoes per second | 113,100 | 126,700 | +12 % |
| | CPU time per echo | 6.5 µs | 5.6 µs | |
| `echo-104` | echoes per second | 119,100 | 134,500 | +13 % |
| | CPU time per echo | 6.0 µs | 5.1 µs | |
| `echo-1000` | echoes per second | 115,700 | 132,800 | +15 % |
| | CPU time per echo | 6.3 µs | 5.2 µs | |
| `wait-50k-sib` | CPU time per request | 13.1 µs | 12.4 µs | |
| | p99 above 100 ms | 83 ms | 80 ms | unchanged |

- `epoll_ctl` calls per wait, from a trace of `record-100`: 2.00 before, 1.00 after.
- The gain is mostly in the kernel: the user cycles per `record-100` echo went from about 3,850 to 3,580 and 3,700.
- Go does 144,500 `record-100` echoes per second with 4.7 µs each (section above).
- **The late replies of #36 stay.** While the second thread of the core is busy, `wait-50k-sib` still falls behind.
- One `echo-104` run of each side had a busy second thread (24 % before, 15 % after) and was the slowest of its
  three. The runs of a side differ by at most 8 % there, 3 % in the other echo loads.

## The standard library before and after, under PoolTasks

Before is upstream's 60c24dd17b52511a87640942ba29cc56fb86b732. The two `std` are built with the same compiler.

| Program | CPU time | 95 % interval |
|---|---|---|
| Echo server, 64 connections, one core, five runs each | 6.6 µs per reply before and after | |
| The same, everything on that core | 9.3 µs per reply before and after | |
| `scheduler-eval` w2, fork and join | +4.6 % | +2.8 to +7.1 % |
| `scheduler-eval` w6, mutex | +6.8 % | +2.6 to +10.2 % |
| `scheduler-eval` w8, many forks | +0.9 % | −2.1 to +2.9 % |
| `scheduler-eval` w4, channel | −13 % | −28 to +16 % |

The four workloads ran 200 times each on four cores, in the order before, now, now, before. The
intervals come from resampling those runs. The cause of the two increases is unknown. The program is
`bench.sched.main` from `bench/scheduler-eval/blood`, built with each `std` as README.md describes for
`pool-before` and `pool-now`:

```sh
BLOOD_THREADS=4 taskset -c 2-5 sched-before w2 pool 4    # and sched-now; w4, w6, w8
```

## Limits

- Server and client share one machine, and other programs ran on it.
- The echo, `wait-open` and `new` loads wait for each reply before the next request, so their delays
  show queueing at full load and not what a client with a fixed rate would see.
- In `wait-open` Go kept a wave of requests together and left 40 % of its core idle. The replies per
  second there are not Go's capacity.
- `short` costs the same in both one-core servers: the ranges overlap, and the difference is a few clock ticks.
- `short` runs at 2,500 connections/s, far below what either server can take. Its maximum is not measured.
- `quiet` and `mixed` use 1,000 connections, not the 9,999 of the plan.
- The network had no connection tracking. Memory is the server process's own, without the kernel's socket buffers.

## The plan's limits, and a recommendation

| Limit, one core against Go with `GOMAXPROCS=1` | Result | |
|---|---|---|
| 10,000 connections, at most 256 MiB added | 47 MiB added, no errors | passed |
| `wait-50k`: p99 and p99.9 at most 2 ms late | 7.96 and 11.8 ms in the planned runs, 0.08 and 1.04 ms on a calm machine | missed; passed only when calm |
| Small requests: at least 80 % of Go | 74 % with 104 and with 1,000 connections | missed |
| Short connections at full load: at least 80 % of Go | not measured | untested |
| Quiet clients beside a download: p99 at most 1.8 ms and below Go's | 0.63 ms, Go 24.2 ms | passed |
| Programs without `GreenTasks`: at most 2 % more CPU | none in the echo server, +4.6 % and +6.8 % in two small programs | missed in part |

The 1.8 ms are the p99 of `quiet`, 0.05 ms, and the time of 128 sends of 64 KiB, 1.7 ms. That time is
calculated from the 4,683 MiB/s of `down`. The single sends were not measured.

**Continue, with fixes:**

1. Fewer system calls per socket wait ([#23](https://github.com/pkieltyka/blood/issues/23)). 80 % of Go needs about 7 % less CPU per small request.
2. Make a request cheaper, which gives the reserve that the late `wait-50k` runs lack
   ([#36](https://github.com/pkieltyka/blood/issues/36)), and repeat `wait-50k-sib` after each step.
3. Find the cause of the extra CPU in the fork and mutex programs ([#35](https://github.com/pkieltyka/blood/issues/35)).

Then measure the missed limits again. New clients under load have no limit in the plan, but Go answers
the last one four times sooner; that comes after these three.

## Multi-core `Net.serve` (1, 2, 4 and 8 cores)

`Net.serve` (`GreenTasks`, `std` at `c1f3f25cce1bc9facdc85aa6d9282511ea4173a8`, same tree as PR #50
head `6a3198dfa9a6da307994073d28b2c0f7e5e913bb`) against Go 1.27.4, for
[issue #25](https://github.com/pkieltyka/blood/issues/25). AMD Ryzen 9 7950X, Linux 7.3.9,
`blood` 0.0.19 (`#80086cc5`) with `--release` and `BLOOD_STD_STORE=0`, `go build` without flags,
`ulimit -n 65536`. Warm-up 3 s, window 10 s, a fresh server per point, randomized order across 112
points (5 runs for one-core `echo-1000` and `new`, 3 runs for all others). Medians with `[min–max]`.
Every reply was checked; none was wrong or missing.

In the older sections above, `green` ran `Net.serve_each`; here and in the current runner, `green`
runs `Net.serve` and `green-each` keeps `Net.serve_each`. This host network namespace has active
`nf_conntrack` (`conntrack=20,000–72,000`); the earlier sections ran without it. One-core
`echo-1000` is about 11 % lower here than there, for Go (137k, was 154k) and for Blood (118k, was
133k after step A). Connection tracking is the likely cause, but it was not measured on its own.
Compare figures only within this table. In a paired check of five rounds on this host, `green-each`
gave 118.0k replies/s with `790af5dc` and 118.2k with `c1f3f25c` (both at 5.49 GHz), so the commits
between those two did not slow it down. One-core points use 4 client workers and 2-, 4- and 8-core
points use 8 for `echo-1000` and `wait-open` (`jobs_of` in `run.blood`); `short` and `new` always
use 4 echo/short workers (plus 1 burst worker for `new`).

### `echo-1000` (thousand replies/s; `p99` ms; `client_idle_pct`)

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) |
|---|---|---|
| 1 (`green-each`) | 118.1 [117.3–118.6] (p99 9.21 ms, idle 73 %) | — |
| 1 | 117.6 [117.1–118.3] (p99 8.95 ms, idle 73 %) | 137.3 [135.9–137.5] (p99 8.22 ms, idle 70 %) |
| 2 | 234.7 [234.2–234.9] (p99 4.59 ms, idle 74 %) | 248.1 [236.8–255.6] (p99 7.93 ms, idle 73 %) |
| 4 | 471.9 [471.3–472.0] (p99 2.33 ms, idle 53 %) | 531.5 [508.2–533.6] (p99 2.64 ms, idle 47 %) |
| 8 | 931.4 [929.8–931.4] (p99 1.36 ms, idle 13 %) | 1,085.3 [1,082.6–1,088.9] \* (p99 1.50 ms, idle 2 %) |

\* Client near saturation (`client_idle_pct` 1–2 %), so this is a lower bound for Go on 8 cores.
Go is ahead in throughput at every core count: 17 % faster on 1 core, 6 % on 2, 13 % on 4, and at
least 17 % on 8. Both scale nearly linearly from 1 to 8 cores: `GreenTasks` reaches 7.92× (with
server CPU per reply flat at 5.7–5.8 µs) and Go reaches at least 7.90× (1,085.3 / 137.3, lower
bound).

### `short` (2,500 connections/s; server CPU time per connection, µs)

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) |
|---|---|---|
| 1 (`green-each`) | 27.2 [27.2–27.6] (p99 0.048 ms) | — |
| 1 | 27.2 [27.2–30.4] (p99 0.049 ms) | 29.6 [29.6–30.4] (p99 0.050 ms) |
| 2 | 28.4 [28.0–28.4] (p99 0.045 ms) | 34.8 [34.4–34.8] (p99 0.050 ms) |
| 4 | 30.0 [29.6–30.0] (p99 0.054 ms) | 32.8 [32.8–32.8] (p99 0.055 ms) |
| 8 | 31.6 [31.6–32.8] (p99 0.057 ms) | 32.8 [32.8–33.2] (p99 0.053 ms) |

`GreenTasks` has lower medians than Go at every core count, though on 1 core the ranges overlap
(27.2–30.4 vs 29.6–30.4 µs) and on 8 cores they meet at 32.8 µs (one 10 ms clock tick is 0.4 µs per
connection here, so 31.6 against 32.8 µs is three ticks). `GreenTasks`'s median rises by 4.4 µs
(+16 %) from 1 to 8 cores (above the single-core spread); the profile below points mainly to sparse
per-core load at 2,500 connections/s, leaving a smaller gap at higher rate open (profile the shared
cancel hub or slots vector before changing them). One `green` run saw a brief foreign-CPU burst
(`foreign_pct=378`), giving the 30.4 µs high end.

### `new` (1,000 new clients onto `echo-1000`; last first reply `first_max`, ms)

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) |
|---|---|---|
| 1 | 129.7 [129.5–130.7] (`own_max` 100.7 ms, idle 73 %) | 39.3 [35.3–44.2] (`own_max` 23.2 ms, idle 70 %) |
| 2 | 51.6 [49.5–64.8] (`own_max` 22.4 ms, idle 53 %) | 33.4 [32.6–34.2] (`own_max` 17.3 ms, idle 50 %) |
| 4 | 33.8 [33.5–33.9] (`own_max` 12.1 ms, idle 13 %) | 31.7 [31.6–32.5] (`own_max` 13.6 ms, idle 6 %) |
| 8 | 32.4 [31.8–33.4] \* (`own_max` 5.3 ms, idle 0 %) | 31.8 [31.7–31.8] \* (`own_max` 10.8 ms, idle 0 %) |

Go answers new clients under load much sooner on 1 core (39.3 vs 129.7 ms for the last new client)
and on 2 cores (33.4 vs 51.6 ms); by 4 and 8 cores both are near 32–34 ms. \* This load has 4 echo
workers that saturate near 580k replies/s, so 4-core Go (6 % client idle) is already close to that
limit and both 8-core points (0 % idle; 585.7k rps for Blood, 571.2k for Go) are client-limited.

### `wait-open` (10,000 open connections, 100 ms waits)

| Cores | `GreenTasks` peak RSS (KiB/conn) | `GreenTasks` thousand rps / p99 ms | Go peak RSS (KiB/conn) | Go thousand rps / p99 ms |
|---|---|---|---|---|
| 1 | 50.3 [50.2–50.5] MiB (5.15) | 71.2 [71.0–71.4] / 44.30 [42.60–44.43] | 40.6 [40.6–40.6] MiB (4.16) | 59.4 [58.7–59.4] / 102.76 [102.24–103.02] |
| 2 | 50.1 [50.1–50.4] MiB (5.13) | 99.8 [99.7–99.8] / 3.17 [2.23–5.60] | 40.9 [40.9–41.0] MiB (4.19) | 91.0 [90.7–91.8] / 39.45 [33.55–40.37] |
| 4 | 50.2 [50.1–50.5] MiB (5.14) | 99.9 [99.9–99.9] / 0.26 [0.24–0.33] | 41.2 [40.9–41.2] MiB (4.21) | 89.4 [88.1–95.7] / 28.51 [16.97–28.64] |
| 8 | 49.7 [49.7–49.7] MiB (5.09) | 99.9 [99.9–99.9] / 0.20 [0.19–0.20] | 41.8 [41.5–41.8] MiB (4.28) | 99.2 [99.0–99.3] / 2.16 [2.11–5.42] |

Blood uses 19 to 24 % more memory per connection than Go (5.09–5.15 vs 4.16–4.28 KiB/connection). In
return it answers more requests on 1, 2 and 4 cores, with a lower p99 at every core count.

### Issue #25 checks

- **One-core parity:** `green` matches `green-each` within spread on `echo-1000` (117.6k vs 118.1k
  replies/s, 5.7 vs 5.8 µs/reply) and `short` (27.2 vs 27.2 µs/connection).
- **Memory per connection:** flat across 1, 2, 4 and 8 cores (5.09 to 5.15 KiB/connection for 10,000
  connections, ~50 MiB total RSS).
- **Idle non-polling:** verified on 1 and 4 carriers (`serve: a call at the top of a program, with
  no scope around it, does not poll (GreenTasks)` passed on PR #50).

### Profile of `short` (1 vs 8 cores)

Measured on `92e37fcbc63bc8441b8a40626883ff6c9a569c11` (`blood` 0.0.19 `#80086cc5`, `ulimit -n 65536`,
2 s warm-up):

- **Shared completion word has no measurable effect at 2,500/s:** five paired rounds in turns (10 s
  window) comparing `std/rt/mem.blood` as-is against spreading `green_completion_word` with
  `^ (live >> 24)` gave identical 8-core medians: `base` 32.0 [31.6–32.0] vs `xor` 32.0
  [31.6–32.0] µs/connection (1 core: 27.6 [27.2–28.0] vs 27.2 [26.8–27.6] µs). `strace -f -c`
  recorded 0 `eventfd` `write` calls across ~6,770 connections (zero cross-carrier wakes:
  `spawn_each_local` waits on its per-carrier channel, not on `live`). `strace -f -e trace=futex`
  confirmed that in `base` the 8 carriers used only 2 completion words (all 7 helper carriers hit
  one word with 3,814 calls, carrier 0 used a second with 516 calls), whereas `xor` spread all 8
  carriers across 8 distinct words (517–564 calls each). At 10,000/s on 8 cores, a single run of
  each gave 28.6 µs (`xor`) vs 29.2 µs (`base`); that 0.6 µs difference was not repeated.
- **The +4.4 µs is likely mainly sparse load per core, with a smaller remainder open:** at 2,500
  connections/s total, 8 cores handle 312 connections/s each (about 1 % busy; a single mid-window
  sample showed 3.31–5.12 GHz on four of the eight cores under `powersave` while 1 core read
  5.49 GHz; deeper sleep states and colder caches are likely contributors, not measured directly).
  Single-run rate controls: 1 core at 10,000/s (5 s window, 50,000 connections, 0.2 µs/tick) took
  27.0 µs/connection; 1 core at 2,500/s took 27.6 µs; 8 cores at 10,000/s (1,250/s per core, 5 s
  window, 0.2 µs/tick) dropped to 29.2 µs (`base`) / 28.6 µs (`xor`); and 1 core at 312/s (8 s
  window, 2,496 connections, 4.0 µs/tick) rose to 36.0 µs (9 ticks vs 7 ticks for 28.0 µs). That
  leaves 1.6 to 2.2 µs open between 8 cores and 1 core at 10,000/s: no 1-core run at 1,250/s was
  taken, and only the completion word was tested on its own (the shared cancel hub and slots vector
  were not isolated). Under `strace -f -c`, per-call times of every syscall—including per-thread
  `rt_sigprocmask` and per-socket `fcntl` and `setsockopt`—were 12–21 % higher on 8 cores at
  2,500/s than on 1 core.
- **Per-connection syscalls under `strace -f -c` (25/connection, identical on 1 and 8 cores):**
  10.0 `fcntl`, 2.0 waiterless `futex(FUTEX_WAKE_PRIVATE)` (99.9 % returning 0 in
  `strace -f -e trace=futex`: 1.0 at task exit on the completion word, 1.0 on the per-carrier
  `more` channel), 2.0 `rt_sigprocmask` (task start), 3.0 `epoll_wait`, 2.0 `accept4` (1 ok, 1
  `EAGAIN`), 2.0 `recvfrom` (data + EOF, 0 `EAGAIN`), 1.0 `sendto`, 1.0 `close`, 1.0 `setsockopt`,
  and 1.0 `epoll_ctl`. `strace -f -c` logged totals without per-call fd or operation arguments; by
  code reading (`std/sys/net.blood`), with 0 `recvfrom` `EAGAIN` errors all 10 `fcntl` calls and
  the 1 `epoll_ctl` (`EPOLL_CTL_MOD`) are on the carrier's listener. Because `strace` slows the
  server, an untraced run may hit a wait on the client's close and add a failed `recvfrom`,
  `fcntl`, `getsockopt`, `epoll_ctl`, and `epoll_wait`.

## Final comparison before lock-in, 2026-12-25

`GreenTasks` and `PoolTasks` on `green-tasks` (`f52cae271d25406138573ddb7436a47562d768fa`, after
cleanup parts A–F, the 512 KiB green stack, and `#100`'s `@cold` stack-frame outlining) against
Go 1.27.4. AMD Ryzen 9 7950X, Linux 7.3.9, `blood` 0.0.22 (`#1ffcba86`) with `--release` and
`BLOOD_STD_STORE=0`, `go build` without flags, `ulimit -n 65536`, active `nf_conntrack`. All
numbers below are from `--release` builds; a `--dev` build touches about 12 KiB (3 pages) of stack
per waiting connection (`6,012 kB` across stack slabs for 500 waiting connections). Medians with
`[min–max]`. Every reply was checked; 0 errors and 0 lost replies.

`PoolTasks` holds about 250 connections (`README.md`), so it runs `echo-104` and `short` (1 core via
`pool-now` on CPU 2; 8 cores via `pool` on CPUs 0–7, 16–23) and does not run `echo-1000` or
`wait-open`. The raw log of the `echo-1000` and `short` runs on `c18f95f9` was not kept; the
tables are the medians and ranges written down at the time.

### `echo-1000` (thousand replies/s; CPU µs/reply; `p99` ms; `client_idle_pct`)

Measured on `c18f95f93650b101adb104fe1627cf8efcfb347f` (five randomized rounds, warm-up 3 s /
window 8 s). On `cff08951699fce0b5b6aca51f8592f91936cbd9a` (`#100`), five alternating 1-core rounds
ran on a busy host (`foreign_pct` up to 2,700 %) and showed no slowdown (`112.9k` [`63.6–121.1k`]
vs `112.3k` [`56.7–120.4k`] replies/s, `6.0` vs `6.1 µs`/reply, peak RSS down from `11.39` to
`7.66 MiB`), so this load was not rerun across 4 and 8 cores.

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) | `PoolTasks` (`echo-104`) |
|---|---|---|---|
| 1 | 123.4 [123.2–123.9] (5.4 µs, p99 8.62 ms, idle 72 %) | 137.6 [136.6–138.2] (4.6 µs, p99 8.18 ms, idle 70 %) | 86.7 [86.4–86.9] (8.4 µs, p99 1.77 ms, idle 77 %) |
| 4 | 492.7 [491.9–494.1] (5.4 µs, p99 2.22 ms, idle 50 %) | 534.0 [525.9–535.4] (4.6 µs, p99 2.59 ms, idle 47 %) | — |
| 8 | 981.7 [977.0–982.1] (5.4 µs, p99 1.22 ms, idle 8 %) | client-limited (`client_idle_pct` 1 % in all 5 rounds) | client-limited (`client_idle_pct` 0 % in all 5 rounds) |

Go is faster on plain echo: `GreenTasks` reaches **89.7 % of Go** on 1 core (5.4 vs 4.6 µs/reply)
and **92.3 % of Go** on 4 cores (5.4 vs 4.6 µs/reply, with lower p99 latency: 2.22 vs 2.59 ms).
`GreenTasks` scales **7.95×** from 1 to 8 cores with flat 5.4 µs/reply CPU. On 8 cores the client
workers saturated on `go8:echo-1000` (1 % idle) and `pool:echo-104` (0 % idle), so those two server
capacities are not reported.

### `short` (2,500 connections/s; server CPU time per connection, µs; `p99` ms; peak RSS)

Measured on `c18f95f93650b101adb104fe1627cf8efcfb347f` (five randomized rounds, warm-up 1 s /
window 8 s, 20,000 connections per window, 0.5 µs per 10 ms tick). On
`cff08951699fce0b5b6aca51f8592f91936cbd9a` (`#100`), five alternating 1-core rounds on the same busy
host (`foreign_pct` up to 2,700 %) showed no slowdown (`26.8` [`26.4–41.2`] vs `26.8` [`26.0–40.4`]
µs/connection), so this load was not rerun across 4 and 8 cores.

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) | `PoolTasks` |
|---|---|---|---|
| 1 | 25.5 [25.5–26.0] (p99 0.044 ms, 2.81 MiB) | 29.0 [29.0–30.0] (p99 0.048 ms, 9.70 MiB) | 34.5 [30.5–35.5] (p99 0.050 ms, 4.37 MiB) |
| 4 | 27.0 [26.5–27.5] (p99 0.046 ms, 3.01 MiB) | 33.0 [32.0–33.0] (p99 0.049 ms, 9.91 MiB) | — |
| 8 | 27.5 [27.5–28.0] (p99 0.050 ms, 3.29 MiB) | 33.0 [32.0–33.0] (p99 0.053 ms, 9.88 MiB) | 29.5 [29.0–32.5] (p99 0.047 ms, 2.93 MiB) |

`GreenTasks` uses less CPU per short connection than Go at 1, 4, and 8 cores and than `PoolTasks`
at 1 and 8 cores, with non-overlapping ranges (25.5 vs 29.0 µs on 1 core, 27.0 vs 33.0 µs on 4,
27.5 vs 33.0 µs on 8; `PoolTasks` 34.5 µs on 1 and 29.5 µs on 8), and uses about a third of Go's
resident memory.

### `wait-open` (10,000 open connections, 100 ms waits)

Measured on `cff08951699fce0b5b6aca51f8592f91936cbd9a` (`#100`; merged `green-tasks`
`f52cae271d25406138573ddb7436a47562d768fa` differs only by `#99`, which touches test files and a
doc comment and adds no runtime code). Five randomized rounds per core count, warm-up 3 s /
window 10 s. External host load disturbed several rounds (`foreign_pct` up to 1,900 %,
`sibling_pct` up to 411 %): round 1 of `green`, `go1`, `go4` (`foreign_pct` 361 %, `sibling_pct`
72 %, p99 48.63 ms), and `green8`, plus round 5 of `go1` (`foreign_pct` 805 %, 53.6k replies/s,
p99 153 ms) and `green8` (`foreign_pct` 450 %, `sibling_pct` 327 %, p99 1.37 ms); all five rounds
are kept in the medians and ranges below.

| Cores | `GreenTasks` peak RSS (KiB/conn) | `GreenTasks` thousand rps / p99 ms | Go peak RSS (KiB/conn) | Go thousand rps / p99 ms |
|---|---|---|---|---|
| 1 | 52.65 [52.63–52.76] MiB (5.39) | 71.2 [58.6–72.2] / 62.26 [44.04–114.56] | 40.61 [40.55–40.93] MiB (4.16) | 58.4 [51.1–58.8] / 106.95 [102.76–157.29] |
| 4 | 52.44 [52.40–52.76] MiB (5.37) | 99.9 [99.9–99.9] / 0.17 [0.17–0.23] | 41.07 [41.04–41.23] MiB (4.21) | 91.4 [88.9–97.4] / 28.18 [11.27–48.63] |
| 8 | 52.21 [52.17–52.41] MiB (5.35) | 99.9 [99.4–99.9] / 0.17 [0.16–11.53] | 41.76 [41.68–41.85] MiB (4.28) | 99.2 [99.1–99.3] / 2.32 [1.86–2.82] |

Go uses less memory for 10,000 waiting connections: `GreenTasks` takes **1.25 to 1.30 times Go's
resident memory** (52.21–52.65 MiB, or 5.35–5.39 KiB/connection — 1 touched 4 KiB stack page per
connection plus runtime/heap structures — against Go's 40.61–41.76 MiB, or 4.16–4.28 KiB/connection).
Ten thousand connections that each wait 100 ms cap the load at 100,000 replies/s: `GreenTasks`
reaches that ceiling on 4 and 8 cores and Go nearly does on 8 (99.9k vs 99.2k does not separate
peak server capacity). By medians, `GreenTasks` is ahead of Go in throughput and p99 latency at 1,
4, and 8 cores (0.17 vs 28.18 ms on 4 cores; 0.17 vs 2.32 ms on 8), while the p99 ranges overlap on
1 core (44.04–114.56 vs 102.76–157.29 ms) and on 8 (0.16–11.53 vs 1.86–2.82 ms).
