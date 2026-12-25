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

Upstream `90e7ff016b498c7b01da267859546799d6766f44` against `green-tasks`
`0cb3a31bd76f7e9c5576a8d746f57088e79a6d2d`, both built with `blood` 0.0.23 (`#8be44806`),
`--release`, `BLOOD_STD_STORE=0`, on AMD Ryzen 9 7950X, Linux 7.3.9, order changed in every round.
"After green" is `green-tasks` after one `GreenTasks` scope in the same process.

Earlier measurements on `blood` 0.0.19 (`60c24dd17b52511a87640942ba29cc56fb86b732`) reported
`+4.6 %` on `scheduler-eval` `w2` (fork and join) and `+6.8 %` on `w6` (mutex). Those came from
`bench/scheduler-eval/blood`, which is a different program; the tables below measure a standalone
cost program, `bench/net-tasks` echo and `short`, and UDP socket churn, and do not repeat
`scheduler-eval`. The `+0.7 ns` on an uncontended lock below is a probable cause of the earlier
mutex row.

**1. Standalone cost program, four code layouts for each column** (ns, median and range):

| Operation | Upstream | `green-tasks` | `green-tasks`, after green |
|---|---|---|---|
| Fork and join, two cores | 261 (219 to 277) | 260 (209 to 521) | 260 (227 to 369) |
| Fork and join, two threads on one core | 521 (289 to 718) | 521 (289 to 946) | 510 (285 to 877) |
| Fork and join, one thread | 77 (76 to 98) | 75 (74 to 97) | 79 (76 to 127) |
| Round trip of two tasks, two cores | 162 (142 to 929) | 163 (142 to 609) | 157 (146 to 392) |
| Round trip of two tasks, one core | 4,478 (4,408 to 6,223) | 4,499 (4,413 to 5,447) | 4,511 (4,425 to 5,411) |
| Uncontended lock | 4.23 (4.13 to 11.5) | 4.89 (4.70 to 6.46) | 4.92 (4.75 to 11.6) |
| Waiterless wake | 271 (265 to 340) | 274 (269 to 327) | 285 (275 to 370) |

The rows with one core and two threads, the round trip on one core, the lock, and the wake come
from 96 runs for each column; the others come from 32.

- **One cost is real:** an uncontended lock takes **+0.7 ns** more (4.23 to 4.89 ns) across all
  four code layouts (4.16–4.30 before vs 4.79–4.93 now on two cores). Probable cause (by reading,
  not isolated): `mutex_self_tid` in `std/sync/mutex.blood` checks whether a green task is running
  because a green task may own a lock.
- A waiterless wake takes about **+3 ns** more (271 to 274 ns), and **+13 ns** more after a green
  scope (285 ns).
- Fork and join on one core has both fast (~350 ns) and slow (~570 ns) runs on both sides (53/96
  slow on upstream, 61/96 on `green-tasks`, 53/96 after green): no clear difference.

**2. Echo of `PoolTasks` (`pool-before` vs `pool-now`), 104 connections, one core, 7 pairs:**

| Metric | Upstream | `green-tasks` |
|---|---|---|
| Replies per second | 94,965 (94,013 to 96,497) | 94,199 (93,856 to 94,709), −0.3 % median pair, slower in 5 of 7 |
| CPU time per reply | 8.0 µs (7.8 to 8.0) | 8.0 µs (7.9 to 8.0) |
| Delay p99 | 1.98 ms (1.88 to 2.03) | 1.93 ms (1.83 to 2.20) |

**Short connections**, 2,500/s, 4 pairs: server CPU time per connection is 36.4 µs on both sides
(36.0 to 37.6 upstream, 36.0 to 38.4 `green-tasks`). Zero errors and zero lost replies.

**3. Opening, binding, and closing a UDP socket**, one core, 16 rounds (ns): upstream 3,938
(3,670 to 4,605), `green-tasks` 3,916 (3,601 to 4,730), after a green socket wait 3,958 (3,757 to
4,587) — within spread (slower in 10 of 16 rounds after a green wait).

**Discarded series:** the first echo series was thrown away because another program on the host
took all 32 hardware threads around 12:17 UTC. The series reported above applied a quiet-host rule
(other programs below 4 CPUs total, sibling thread of the server's core at most 10 %); all 7 echo
pairs and all 4 `short` pairs passed. The microbenchmark and UDP sections kept all runs, including
isolated busy spikes that explain their upper maxima.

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

## Final comparison before lock-in, 2026-12-25 (`blood` 0.0.23)

`GreenTasks` and `PoolTasks` on rebased `green-tasks` (`0cb3a31bd76f7e9c5576a8d746f57088e79a6d2d`,
sitting on upstream `90e7ff016b498c7b01da267859546799d6766f44`) against Go 1.27.4. AMD Ryzen 9
7950X, Linux 7.3.9, `blood` 0.0.23 (`#8be44806`) with `--release` and `BLOOD_STD_STORE=0`,
`go build` without flags, `ulimit -n 65536`, active `nf_conntrack`.

All numbers below are from `--release` builds; a `--dev` build touches about 12 KiB (3 pages) of
stack per waiting connection. Disassembly on `blood` 0.0.23 confirms `#100`'s `@cold` stack-frame
outlining held across the rebase (`std.os.host_cpu` frame 24 B with `@cold`
`std.os.uname_arch_raw` 1,544 B; `std.rt.green_poller_ensure` frame 40 B with `@cold`
`std.rt.green_poller_open_cold` 1,080 B), keeping waiting connections on a single touched 4 KiB
stack page.

**Quiet-host rule:** every table below reports medians and `[min–max]` across 5 clean randomized
rounds per point. A round counts only when foreign CPUs stay below 400 % (`< 4` CPUs total) and
the idle sibling hardware threads of the server's cores stay at most `10 % * cores` (`<= 10 %` on
1 core, `<= 40 %` on 4 cores, `<= 80 %` on 8 cores). Every reply was verified; 0 errors and 0 lost
replies across all kept rounds.

**Discarded rounds:**
- Earlier unused series: a first five-round series of `echo-104` and `echo-1000` (1, 4, and 8 cores)
  taken before the quiet-host rule was applied was discarded in full (mostly lower for both sides;
  on 4-core `echo-1000`, medians were 458.0k for `GreenTasks` and 482.9k for Go, ratio 94.8 %).
- 1 core: `echo-104` 3 rounds (attempts 1–3), `echo-1000` 0, `short` 6 (attempts 2–6, 9),
  `wait-open` 1 (attempt 2).
- 4 and 8 cores: `short` 2 (attempts 1, 4), `wait-open` 0. On `echo-104` and `echo-1000`, the
  sibling limit was **changed after the runs** from `sibling_pct <= 10` (the 1-core threshold,
  which discarded every multi-core attempt) to `sibling_pct <= 10 * cores`. Across all logged
  attempts under the new limit, 19 of 20 pass for `echo-104` (attempt 6 failed with
  `sibling_pct = 94 %` on 8 cores) and 6 of 9 pass for `echo-1000` (attempts 1, 7, 8 failed
  `sibling_pct <= 80 %`). The tables below take the first 5 clean attempts under the new limit
  (attempts 1–5 for `echo-104`, attempts 2–6 for `echo-1000`). Comparing those 5 counted rounds
  against **all** logged attempts on 4 cores, three metrics move by more than 1 %: Go `echo-1000`
  replies/s rises from 516.6k to 524.0k (+1.4 %, 9 attempts; `GreenTasks` moves from 490.1k to
  490.7k, +0.1 %, putting the ratio at **93.7 %** over all attempts vs 94.9 % in the 5 counted
  rounds), `GreenTasks` `echo-1000` CPU time per reply moves from 5.5 to 5.4 µs (−1.8 %, 9 attempts
  — one step of the log's rounding), and `GreenTasks` `echo-104` p99 rises from 0.264 to 0.272 ms
  (+2.9 %, 20 attempts; replies/s ratio moves from 95.9 % to 95.6 %, 498.2k vs 521.2k). Across all
  clean attempts, `GreenTasks` p99 is 2.44 ms at `echo-1000` (6 attempts) and 0.267 ms at
  `echo-104` (19 attempts).

### `echo-104` (104 connections for all three; thousand replies/s; CPU µs/reply; `p99` ms; `client_idle_pct`)

Warm-up 3 s, window 8 s. `PoolTasks` runs `pool-now` on 1 core (CPU 2) and `pool` on 8 cores
(CPUs 0–7, 16–23).

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) | `PoolTasks` |
|---|---|---|---|
| 1 | 122.5 [119.4–123.3] (5.5 µs, p99 0.93 ms, 3.29 MiB, idle 72–73 %) | 135.7 [135.3–136.6] (4.7 µs, p99 1.50 ms, 5.03 MiB, idle 70–71 %) | 85.9 [85.4–86.1] (8.5 µs, p99 1.97 ms, 5.13 MiB, idle 76–77 %) |
| 4 | 498.4 [495.5–501.7] (5.4 µs, p99 0.26 ms, 3.45 MiB, idle 46–51 %) | 519.8 [515.0–522.9] (4.8 µs, p99 0.60 ms, 5.30 MiB, idle 47–49 %) | — |
| 8 | *(row omitted: client-limited)* | *(row omitted: client-limited)* | *(client-limited: `client_idle_pct` 0 % in all 5 rounds)* |

On 1 core `GreenTasks` reaches **90.3 % of Go** (and **1.43× `PoolTasks`**) with lower p99
(0.93 vs 1.50 and 1.97 ms) and less RSS (3.29 vs 5.03 and 5.13 MiB). On 4 cores `GreenTasks`
reaches **95.9 % of Go** with lower p99 (0.26 vs 0.60 ms). On 8 cores the client workers saturated
(`pool` 0 % idle in all 5 rounds; `green8` 1–5 %, `go8` 5–7 %), so the 8-core row is omitted.

### `echo-1000` (1,000 connections; thousand replies/s; CPU µs/reply; `p99` ms; `client_idle_pct`)

Warm-up 3 s, window 8 s. `PoolTasks` holds ~250 connections and does not run `echo-1000`.

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) |
|---|---|---|
| 1 | 121.6 [121.1–122.7] (5.6 µs, p99 9.86 ms, 7.64 MiB, idle 72 %) | 137.2 [136.7–139.2] (4.7 µs, p99 8.36 ms, 8.07 MiB, idle 67–70 %) |
| 4 | 490.1 [483.8–492.4] (5.5 µs, p99 2.54 ms, 7.71 MiB, idle 50–51 %) | 516.6 [509.5–526.3] (4.6 µs, p99 2.73 ms, 8.33 MiB, idle 47–49 %) |
| 8 | *(row omitted: client-limited)* | *(client-limited: `client_idle_pct` 1 % in all 5 rounds)* |

Go is faster on plain echo: `GreenTasks` reaches **88.6 % of Go** on 1 core (5.6 vs 4.7 µs/reply)
and **94.9 % of Go** on 4 cores (**93.7 %** over all 9 attempts; 5.5 vs 4.6 µs/reply, p99 2.54 vs
2.73 ms). On 8 cores the client saturated against `go8` (`client_idle_pct` 1 % in all 5 rounds;
`green8` itself ran at 8–9 % client idle), so the 8-core row is omitted.

### `short` (2,500 connections/s; server CPU time per connection, µs; `p99` ms; peak RSS)

Warm-up 1 s, window 8 s (20,000 connections per window, 0.5 µs per 10 ms tick).

| Cores | `GreenTasks` (`Net.serve`) | Go (`GOMAXPROCS=N`) | `PoolTasks` |
|---|---|---|---|
| 1 | 26.5 [25.5–27.0] (p99 0.06 ms, 2.81 MiB) | 30.0 [29.5–31.0] (p99 0.06 ms, 9.44 MiB) | 37.0 [35.5–38.5] (p99 0.07 ms, 4.39 MiB) |
| 4 | 27.5 [26.5–28.5] (p99 0.05 ms, 2.99 MiB) | 33.0 [32.5–34.5] (p99 0.05 ms, 9.88 MiB) | — |
| 8 | 29.0 [28.0–30.5] (p99 0.06 ms, 3.24 MiB) | 34.0 [33.0–35.0] (p99 0.06 ms, 9.99 MiB) | 30.0 [29.5–31.0] (p99 0.05 ms, 2.94 MiB) |

`GreenTasks` uses less CPU per short connection than Go at 1, 4, and 8 cores (non-overlapping
ranges) and uses about a third of Go's resident memory. Against `PoolTasks`, `GreenTasks` is
faster on 1 core (26.5 vs 37.0 µs); on 8 cores the ranges overlap (28.0–30.5 vs 29.5–31.0 µs).

### `wait-open` (10,000 open connections, 100 ms waits)

Warm-up 3 s, window 10 s.

| Cores | `GreenTasks` peak RSS (KiB/conn) | `GreenTasks` thousand rps / p99 ms | Go peak RSS (KiB/conn) | Go thousand rps / p99 ms |
|---|---|---|---|---|
| 1 | 52.65 [52.64–52.69] MiB (5.39) | 69.1 [66.7–69.8] / 57.93 [50.33–70.78] | 40.59 [40.52–40.68] MiB (4.16) | 58.0 [57.5–58.3] / 105.91 [103.55–107.48] |
| 4 | 52.50 [52.39–52.66] MiB (5.38) | 99.9 [99.9–99.9] / 0.19 [0.16–0.36] | 41.22 [41.04–41.37] MiB (4.22) | 91.6 [89.6–93.7] / 26.02 [21.69–28.31] |
| 8 | 52.14 [51.91–52.43] MiB (5.34) | 99.9 [99.9–99.9] / 0.18 [0.17–0.22] | 41.71 [41.70–41.78] MiB (4.27) | 99.2 [99.0–99.3] / 2.19 [1.86–5.57] |

Go uses less memory for 10,000 waiting connections: `GreenTasks` takes **1.25 to 1.30 times Go's
resident memory** (52.14–52.65 MiB, or 5.34–5.39 KiB/connection — 1 touched 4 KiB stack page per
connection plus runtime/heap structures — against Go's 40.59–41.71 MiB, or 4.16–4.27 KiB/connection).
Ten thousand connections waiting 100 ms cap the load at 100,000 replies/s: `GreenTasks` reaches
that ceiling on 4 and 8 cores and Go nearly does on 8 (99.9k vs 99.2k does not separate peak
server capacity). `GreenTasks` has lower p99 latency than Go at 1, 4, and 8 cores with
non-overlapping ranges (57.93 vs 105.91 ms on 1 core; 0.19 vs 26.02 ms on 4; 0.18 vs 2.19 ms on 8).

## HTTP: `PoolTasks` vs `GreenTasks` vs `http.serve` vs Go

Sources: [http/](http/) (`green`, `pool`, `http-serve`) and
[../scheduler-eval/go/](../scheduler-eval/go/) (`httpserver`, `httpclient`). Measured on
`green-tasks` `0cb3a31bd76f7e9c5576a8d746f57088e79a6d2d`, `blood` 0.0.23 (`#8be44806`) `--release`
`BLOOD_STD_STORE=0`, Go 1.27.4, AMD Ryzen 9 7950X, Linux 7.3.9, `ulimit -n 65536`.

**Servers and parity:**
- `green` (`http_bench.green.main`) and `pool` (`http_bench.pool.main`) run the exact same
  `http.App` (`Hello`) and `serve_conn` loop from `pkg/http/README.md` (`Net.serve` with
  `backlog: 4096`, `max_conns: 10_000`, `drain: 5 s`, `http.Config {}`), differing only in
  `provide { std.sys.Host, std.tasks.GreenTasks }` vs `provide { std.sys.Host, std.tasks.PoolTasks }`.
- `pool-max` is the same `pool` binary launched with `BLOOD_THREADS=4096`.
- `http-serve` (`http_bench.serve.main`) is the stock single-loop `http.serve_with` with
  `ServeOptions { max_conns: 12_000 }`. On Linux 7.3.9 it runs on **`io_uring`** (not `Poll`),
  on 1 core only.
- `go` (`net/http`) is `http.NewServeMux()` with `GET /{$}` and `&http.Server{Handler: mux}`. The
  measured `http-go` (and `http-client`) binaries were built standalone (`go build -o http-go
  main.go`, outside any `go.mod`; `go version -m` reports `go1.27.4`, `path
  command-line-arguments`, `CGO_ENABLED=1`, `GOARCH=amd64`, `GOOS=linux`, `GOAMD64=v1`, with no
  `DefaultGODEBUG` line, so Go 1.27 defaults applied). Because `bench/scheduler-eval/go/go.mod`
  pins `go 1.21` (language version 1.21 and Go 1.21 `GODEBUG` defaults including
  `httpmuxgo121=1`), `bench/scheduler-eval/go/httpserver/main.go` adds `//go:debug default=go1.27`
  directly above `package main` so building `./httpserver` inside that module clears the 1.21
  `GODEBUG` defaults and matches the measured binary's routing and runtime defaults without
  changing `go.mod`.
- All four servers return the exact same HTTP/1.1 response byte-for-byte apart from `Date` and
  header order (`HTTP/1.1 200 OK`, `Content-Type: text/plain`, `Content-Length: 6`, body `hello\n`),
  verified on every request by the client.
- **Timeouts:** Blood's `http.Config {}` enforces `idle_ms = 60,000` (60 s), `write_ms = 30,000`
  (30 s), `linger_ms = 2,000` (2 s), `max_body = 1 MiB` (`read_progress_ms = 0`,
  `linger_max_bytes = 0`). In `green` and `pool`, socket timeouts are set once per connection and
  checked between waits (so a stalled read or write can hold its slot up to `2 * idle_ms` or
  `2 * write_ms`); `http-serve` enforces them per reactor turn. Go's default
  `&http.Server{Handler: mux}` sets no read, write, or idle timeouts (`0` = unlimited).

**Pinning and quiet-host rule:** server pinned to CPUs `2` (1 core), `0-3` (4 cores), or `0-7`
(8 cores); sibling hardware threads (`18`, `16-19`, `16-23`) left empty; client pinned to CPUs
`8-15,24-31` (`GOMAXPROCS=16`). The client never saturated (peak `client_cpu_pct` 922 % out of
1,600 % on 8-core `ka64`). Five clean randomized rounds per point under `foreign_pct < 400` and
`sibling_pct <= 10 * cores`. Note that `httpclient` excludes both the server's CPUs and all 16
client CPUs (`8-15,24-31`) from `foreign_pct`, so external load on the client CPUs is not seen by
`foreign_pct`; on 8 cores only the 8 sibling CPUs (`16-23`) remain, so `foreign_pct` equals
`sibling_pct` on every 8-core line and the 400 % limit adds nothing beyond `sibling_pct <= 80 %`.
Discarded rounds: `ka64` 1c 3, 4c 0, 8c 5; `wait1k` 1c 19 (host background build during first
attempt), 8c 0; `wait10k` 1c 0, 8c 0. Zero request errors on served connections across all kept
rounds.

### Load 1: 64 kept-alive connections (`ka64`, warm-up 3 s, window 10 s)

Medians and `[min–max]` (thousand req/s; server CPU µs/req; p99 ms; peak RSS MiB; OS threads):

| Cores | `GreenTasks` | `PoolTasks` (same code) | Go (`net/http`) | `http-serve` (`io_uring`, 1 loop) |
|---|---|---|---|---|
| 1 | 110.8 [109.4–111.8] (6.28 µs, p99 0.65 ms, 3.56 MiB, 1 thr) | 81.2 [80.9–81.7] (8.90 µs, p99 2.28 ms, 4.42 MiB, 68 thr) | 89.4 [88.9–91.7] (7.97 µs, p99 1.44 ms, 13.25 MiB, 4 thr) | **147.8 [145.8–147.9]** (4.00 µs, p99 0.72 ms, 2.98 MiB, 1 thr) |
| 4 | **433.5 [431.3–434.7]** (6.41 µs, p99 0.20 ms, 3.69 MiB, 4 thr) | 334.5 [333.4–338.6] (8.82 µs, p99 0.49 ms, 4.40 MiB, 68 thr) | 331.4 [331.2–332.4] (8.20 µs, p99 0.77 ms, 15.53 MiB, 9–10 thr) | — |
| 8 | **763.5 [752.5–786.4]** (6.67 µs, p99 0.15 ms, 3.88 MiB, 8 thr) | 655.9 [651.7–659.6] (8.96 µs, p99 0.30 ms, 4.40 MiB, 68 thr) | 597.1 [574.3–599.0] (9.10 µs, p99 0.56 ms, 16.41 MiB, 14–17 thr) | — |

- On 1 core, the stock single-loop `http.serve` (`io_uring`) is the fastest server here (**147.8k**
  req/s, 4.00 µs/req, 2.98 MiB), beating `GreenTasks` by 33 % because it avoids per-connection
  stacks and epoll readiness round trips. It does not scale past 1 core.
- Across 1, 4, and 8 cores, `GreenTasks` beats `PoolTasks` on the exact same server code
  (**1.36×**, **1.30×**, **1.16×** throughput; 1–8 OS threads vs 68) and beats Go's `net/http`
  (**1.24×**, **1.31×**, **1.28×** throughput; lower p99; 3.56–3.88 vs 13.25–16.41 MiB).

### Load 2: 1,000 and 10,000 open connections (`wait1k`, `wait10k`, 1 req/s per served conn, 10 s)

**1 core:**

| Load (1c) | Server | Served | req/s | Server CPU µs/req | p99 µs | Peak RSS (MiB) | Threads |
|---|---|---|---|---|---|---|---|
| 1,000 conns | `http-serve` (`io_uring`) | 1,000 / 1,000 | 1,000.0 | **11.0 [11.0–12.0]** | **46.7 [44.6–62.5]** | **7.18 [7.16–7.18]** | 1 |
| 1,000 conns | `green` (`GreenTasks`) | 1,000 / 1,000 | 1,000.0 | 13.0 [13.0–14.0] | 50.3 [46.7–129.1] | 15.79 [15.77–15.84] | 1 |
| 1,000 conns | `go` (`net/http`) | 1,000 / 1,000 | 1,000.1 | 23.0 [22.0–25.0] | 67.1 [64.4–78.6] | 36.00 [35.85–37.73] | 4–5 |
| 1,000 conns | `pool` (`PoolTasks`) | **252 / 1,000** | 252.1 | 87.3 [87.3–115.1] | 58.6 [53.8–66.4] | 9.25 [9.22–9.27] | **255** |
| 1,000 conns | `pool-max` (`BLOOD_THREADS=4096`) | **252 / 1,000** | 252.1 | 95.2 [87.3–119.0] | 68.7 [58.6–90.0] | 9.11 [9.11–9.11] | **255** |
| 10,000 conns | `http-serve` (`io_uring`) | 10,000 / 10,000 | 9,999.2 | **7.4 [6.9–7.8]** | **137.1 [125.6–157.1]** | **47.71 [47.71–47.72]** | 1 |
| 10,000 conns | `green` (`GreenTasks`) | 10,000 / 10,000 | 9,999.7 | 9.1 [8.6–9.4] | 161.1 [156.2–164.5] | 133.51 [133.46–133.57] | 1 |
| 10,000 conns | `go` (`net/http`) | 10,000 / 10,000 | 9,999.0 | 13.4 [12.6–13.5] | 249.6 [217.8–271.2] | 292.70 [291.19–294.07] | 4–5 |
| 10,000 conns | `pool` (`PoolTasks`) | **252 / 10,000** | 252.1 | 95.2 [83.3–111.1] | 59.9 [58.7–78.4] | 9.27 [9.24–9.29] | **255** |
| 10,000 conns | `pool-max` (`BLOOD_THREADS=4096`) | **252 / 10,000** | 252.1 | 95.2 [83.3–111.1] | 58.4 [55.8–65.7] | 9.11 [9.11–9.11] | **255** |

**8 cores:**

| Load (8c) | Server | Served | req/s | Server CPU µs/req | p99 µs | Peak RSS (MiB) | Threads |
|---|---|---|---|---|---|---|---|
| 1,000 conns | `green` (`GreenTasks`) | 1,000 / 1,000 | 1,000.0 | **26.0 [25.0–27.0]** | 240.5 [172.3–247.5] | **16.07 [16.02–16.09]** | 8 |
| 1,000 conns | `go` (`net/http`) | 1,000 / 1,000 | 1,000.1 | 39.0 [39.0–40.0] | **71.6 [71.4–73.3]** | 40.09 [39.43–40.25] | 11–13 |
| 1,000 conns | `pool` (`PoolTasks`) | **252 / 1,000** | 252.1 | 103.2 [99.2–103.2] | 66.3 [62.6–66.6] | 9.11 [9.09–9.11] | **255** |
| 1,000 conns | `pool-max` (`BLOOD_THREADS=4096`) | **252 / 1,000** | 252.1 | 103.2 [99.2–107.1] | 65.0 [63.4–66.9] | 9.10 [9.10–9.11] | **255** |
| 10,000 conns | `green` (`GreenTasks`) | **9,888 [9,886–9,925] / 10,000** \* | 9,886.7 | **12.8 [12.5–13.0]** | 78.1 [74.9–80.4] | **132.36 [132.31–132.88]** | 8 |
| 10,000 conns | `go` (`net/http`) | **10,000 / 10,000** | 9,999.3 | 20.7 [20.7–21.3] | **72.9 [72.8–73.6]** | 296.64 [286.85–302.63] | 12 |
| 10,000 conns | `pool` (`PoolTasks`) | **252 / 10,000** | 252.1 | 103.2 [99.2–107.1] | 65.0 [64.3–67.9] | 9.11 [9.10–9.11] | **255** |
| 10,000 conns | `pool-max` (`BLOOD_THREADS=4096`) | **252 / 10,000** | 252.1 | 103.2 [103.2–107.1] | 64.4 [64.0–71.2] | 9.11 [9.10–9.11] | **255** |

- **`PoolTasks` stops at 252 concurrent connections even with `BLOOD_THREADS=4096`:** the runtime
  caps OS threads per pool in `std/rt/sync.blood` via `total_os_threads_max_for_pids`
  (`max(256, min(cpus, POOL_MAX_SLOTS) * 16)`) and `pool_cap_for_budget` (reserving 2 units,
  leaving 254 carrier slots plus 1 rescue thread = 255 threads, so 252 connection tasks run and
  the remaining 748 or 9,748 connections time out waiting for a worker).
- **1 core `wait1k` and `wait10k`:** `http-serve` (`io_uring`) again leads in CPU, p99, and RSS
  (47.71 MiB at 10,000 connections, 4.9 KiB/conn). `GreenTasks` serves all 10,000 connections on
  1 thread in 133.51 MiB (13.7 KiB/conn, 2.2× less than Go's 292.70 MiB / 30.0 KiB/conn), with
  lower CPU (9.1 vs 13.4 µs) and lower p99 (161.1 vs 249.6 µs).
- **\* 8-core `wait10k` `SO_REUSEPORT` bucket skew:** `green_main.blood` passes `max_conns = 10_000`
  (matching `pkg/http/README.md`). `Net.serve` splits `10_000` evenly across 8 `SO_REUSEPORT`
  listeners (`1,250` slots per carrier). Because per-carrier accept counts were not logged, the
  75–114 unaccepted connections out of 10,000 are probably kernel hash skew sending slightly more
  than `1,250` connections to the busiest 1–2 carriers until slots free. On 1 core (`10_000 / 1`)
  all 10,000 are served; raising `max_conns` with headroom avoids bucket skew on multi-core
  `SO_REUSEPORT`.
- **8-core p99:** Go has lower p99 latency than `GreenTasks` on 8-core `wait1k` (71.6 vs
  240.5 µs) and slightly lower on 8-core `wait10k` (72.9 vs 78.1 µs), while `GreenTasks` uses less
  CPU (26.0 vs 39.0 µs on `wait1k`; 12.8 vs 20.7 µs on `wait10k`) and 2.2–2.5× less memory
  (16.07 vs 40.09 MiB; 132.36 vs 296.64 MiB).
