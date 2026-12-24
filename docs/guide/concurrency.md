# Concurrency and Parallelism

Task code `needs { std.tasks.Tasks }`. Provide `std.tasks.PoolTasks` (OS threads, inline with `width() == 1` on `wasm32`) or `std.tasks.GreenTasks` ([many waiting tasks on one thread](#green-tasks)) in `main` or a test. `main` omits `Tasks` from `needs`.

`blood test --engine vm` runs `std.tasks.Tasks.Deterministic` on fibers: `std.tasks.sleep` waits in virtual time, and `std.tasks.SimClock` moves `std.sys.Clock` with it. Natively, deterministic forks run inline: the first `race` arm can beat a shorter sleep. `SimClock` stays at zero and skips sleeps. `sleep` can block. Real services and `PoolTasks` forks can make a test native; `--engine vm` refuses it.

On WebAssembly, tasks run in turn. A `Channel.recv` that needs a later task never returns, even in `with_timeout`; `recv_timeout` gives `Timeout` at once.

## Scoped tasks
- `scope { ... }` joins on exit. `scope(max_concurrency = N)` takes integer literal `N`; waiting forks may run queued work. Use `std.tasks.for_n_bounded` for a runtime limit.
- `fork { expr }` -> linear `Task<T,E>`; `Task.join(move t) -> Result<T,E>`, `Task.join_ok(move t) -> T` (tasks that can't fail), `Task.cancel(move t)` (scope joins).
- `all { a(), b() }`: failure cancels and joins siblings, then propagates. `race` cancels siblings on first result and joins all. `race_ok` waits for first success, else returns first error.
- `with_timeout(d) { ... }` cancels, joins, fails `std.tasks.Timeout` (`d <= 0` immediately); blocked work needs concurrent `Tasks`.
- `scope_token()->CancelToken` (`is_cancelled`,`cancel`); `CancelSource` (`new`,`token`,`share`,`cancel`,`close`). Cancelling wakes `sleep`, `CancelToken.wait`, `WaitFlag.wait_cancel`, `Channel.recv`/`send` and, except on VM fibers, `wait_any`. Calls that wait for the other side of a `std.sys.Net` or `std.sys.Unix` socket normally stop too, except in a `defer` or `errdefer`: they fail with a `std.sys.IoError` whose `kind` is `.Other { code: std.os.ECANCELED }`. It doesn't wake `Semaphore.acquire` or `Latch.wait` (use `_timeout`).

## Parallel CPU work
`std.tasks.Tasks.width()` gives `PoolTasks` parallelism.
- `par_map(items, f) -> Vec<U>` preserves order; `par_for(items, f)` visits all items even if cancelled.
- `par_map_dynamic(items, chunk_len, f)` work-steals; `par_for_chunks_mut(items, chunk_len, f)` gets `(chunk_index, disjoint mut slice)`, `chunk_len == 0` traps; cancelling skips no chunk.
- Workers reach only `shareable` services/state (`Mutex`, `Atomic`). Channels, locks and most `std.sys` I/O lend the slot while threads remain; most `std.os`, `Bytes.read_from_fd` and C calls don't. If all pool threads (`Tasks.carrier_limit()`) wait outside join/scope on a queued task, it hangs.

## Green tasks
`provide { std.tasks.GreenTasks } { ... }` runs every `fork` of a scope on the thread that opened the outermost scope, each on its own stack. A task that waits hands the thread to the next one, so thousands of waiting tasks need no more threads.

```blood
provide { std.tasks.GreenTasks } {
    scope {
        let answers = std.sync.Channel.new<u64>(16u64)
        let asker = fork { try { answers.recv()? } catch { std.sync.ChannelClosed {} => 0u64 } }
        let _ = answers.send(42u64)
        assert std.tasks.Task.join_ok(move asker) == 42u64
        std.sync.Channel.release(move answers)
    }
}
```

**Use it** for many tasks that mostly wait for each other, a channel, a lock, a timer or a socket. **Use `PoolTasks`** for CPU work: tasks on one carrier never run concurrently (`Net.serve` uses several). Keep one outer scope open instead of opening one per item: each outermost scope sets up and frees its stacks.

These waits switch tasks: `Task.join`, scope exit, `Channel`, `Mutex`, `Semaphore`, `WaitFlag`, `Latch`, `Barrier`, `CancelToken`, `std.tasks.sleep`, `Clock.Live` sleeps, `wait_any` (channels, timers, descriptors), `std.sys.Poll.Live.wait`, blocking `std.sys.Net.Live` (`accept`, `connect`, `send`, `recv`, `send_to`, `recv_from`), and `std.sys.Dns.Live.resolve` when a blocking worker is free (cancel waits for it). After 16 ready socket or `Poll.Live.wait` calls without switching, a task yields once so siblings and quiet descriptors run; blocking sends slice to 256 KiB per write (non-blocking `send_from`/`send_vectored2` do not and may hold the thread). Everything else holds the thread: computation, file calls (`sendfile`'s fallback read too), `std.sys.run_batch`, `Dns.Live.resolve` when all blocking workers are busy, and C calls.

**Where it works:** Linux x86-64 programs. On other targets, in library and `--export-rt` builds, with `BLOOD_RT_LOCKDEP=1`, or with a CPU shadow stack or a system call it needs missing, the same program runs on `PoolTasks`.

Write tasks so that these cannot happen:
- **Spinning on an atomic** until a sibling changes it never ends. Wait on a `WaitFlag` or a channel.
- **`par_map` and `par_for`** run one item after another, because `width()` is 1. Items that wait for each other hang; `fork` them.
- **Deep recursion:** a task has about 240 KiB of stack. Past that the program stops with `possible stack overflow`.
- **Pool work inside a green scope traps:** a `PoolTasks` or `OffPoolTasks` fork, and a join of their handles, finished ones too. A `par_map` on `PoolTasks` in there traps as well, except where the pool has one worker (`BLOOD_THREADS=1` or one CPU): it then forks nothing.
- A cancel does not wake a `fork` that waits for a place in a full `max_concurrency` scope.
- **Sockets on a carrier:** a cancelled scope wakes a waiting `Net.Live` call with `std.os.ECANCELED` (a socket's own time limit fails `WouldBlock`, a `Net.connect` timeout `TimedOut`). After a cancelled or timed-out `send`, part of the data may already be out, so close the connection. Set socket limits with `Net.set_timeouts`: one set by native code may go unseen, and the wait never ends. Accept on one carrier per listener: while one carrier accepts, a second thread on the same listener can get `WouldBlock` or block in `accept` with all its tasks.

**Not supported, and nothing stops you:**
- Closing a watched descriptor with C `close`/`dup2`, not `Net.close` or `std.os.close`: a waiting task may never wake. Nor may a thread close a descriptor another thread still uses (`Net.close(move fd)` prevents this for owned handles).
- `@budget(max_steps: ...)` in a function that waits: another task can change its count, so the limit can be passed without a trap, or trap too early.
- Waiting inside a C callback that has captures or can fail, when the C function takes no context argument. The callback can run with another task's captures and **corrupt memory**.
- A process `fork()` in three cases. From inside a green task: the child loses the waiting siblings. From the outer scope's own code while tasks wait: the child loses them, and hangs if it waits for one. Do not fork while green tasks wait, from another thread too, or with a lookup in progress. From process 1 of a namespace into a new process namespace while green tasks start for the first time: the child waits forever. In any other child forked during that first start, green tasks are off and `PoolTasks` runs.

Three rare limits:
- If C code gave the thread its own signal stack, it is kept. One below about 12 KiB, or freed or turned off by its owner, can lose the `possible stack overflow` text; the program still ends with `SIGSEGV`.
- An open descriptor that a task has waited on can count against `fs.epoll.max_user_watches`. Past it waits fail with `ENOSPC`.
- If the system clock stops, fails or jumps, a sleep can end early or late. When the thread goes idle, it still ends.

## Servers
`std.sys.Net.serve(addr, std.sys.ListenOptions {}, 10_000u64, std.time.seconds(10)) { conn => ... }?` listens across green carriers (up to the limit), handles each connection in a task (at most 10,000 at once), then closes it. Examples: `blood show --docs std.sys.Net.serve`.
- **Stop:** cancel the calling scope's `scope_token()`. The listeners close; handlers are cancelled after the grace time (fourth argument).
- **A listener of your own:** `Net.serve_each(listener, ...)`, on one core. Under `PoolTasks`, or `GreenTasks` running on it, a cancel wakes no blocked `accept` or `recv` there: make it non-blocking, and limit `recv` with `Net.set_timeouts` (on Linux `accept` too).
- Don't `fork` per `accept`: it can't own the `Fd`. Other items: `std.tasks.spawn_each`.

## Atomics, Mutex, Shared
- `std.sync.Atomic<T>`: inline `Portable + Shareable` int/bool. `Atomic.new(move v)`, `a.load(o)`, `a.store(v, o)`, `Atomic.into_inner(move a)`; ints add `fetch_add(v, o)`; `a.compare_exchange(expected, desired, ok, fail) -> (T, bool)`; `std.sync.Ordering.{Relaxed,Acquire,Release,AcqRel,SeqCst}`. Borrow across scoped `fork`s; `Shared.new_atomic<u64>(0)` escapes.
- `std.sync.Mutex<T>`: inline linear zero-heap lock. `Mutex.new(move v)`, `m.with { mut v => ... }` (borrows without `mut`), `Mutex.into_inner(move m)`. Re-entry/poison trap; failure unlocks.
- `std.sync.Shared<T>`: linear atomic-RC. `new(v)`, `share()` (in `fork`), `with(f)`; `new_mutex(v)`, `Shared.with_mutex(s, f)` (forwards `fails`), `try_with_mutex`; release: `Shared.release`/`release_mutex`/`release_atomic`.

## Channels
`std.sync.Channel<T>`: linear MPMC FIFO, `T: ?Discard + std.Portable`. `Channel.new(cap)` (0 = unbounded).
- `ch.try_send(move item)` gives `.Ok(())`, `.Err(.Full { item })` or `.Err(.Closed { item })`; `ch.try_recv()` gives `.Ok(item)`, `.Err(.Empty)` or `.Err(.Closed)`.
- `ch.send(move item)` blocks; `ch.recv() -> T fails { ChannelClosed }` blocks until item or closed-empty. In a cancelled scope both answer closed instead of waiting.
- `Channel.close(ch)` wakes waiters, keeps handle; consume: `Channel.release(move ch)` (discardable `T`) or `close_drain(move ch) { move item => ... }`/`into_vec(move ch)` (linear `T`).
- Sinks: `ch.sink()`, `Sink.share(s)`, `s.try_send`/`s.send`, `Sink.close(s)` (all producers), `Sink.release(move s)` (last sink closes and wakes).
- Close inputs before joining; bounded outputs before joining blocked senders.
- `std.sync.WaitFlag` signals without an fd: `new()`, `notify_all()`, `wait_timeout(timeout_ns) -> bool`, `WaitFlag.close(move f)`.

See also: `blood guide language`, `blood guide std`, `blood map --sig std.tasks.par_map`
