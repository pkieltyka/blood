package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	reqBytes   = []byte("GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: keep-alive\r\n\r\n")
	wantStatus = []byte("HTTP/1.1 200 OK\r\n")
	wantBody   = []byte("hello\n")
)

type connState struct {
	c   net.Conn
	r   *bufio.Reader
	buf [64]byte
}

func doOne(cs *connState, deadline time.Duration) error {
	if deadline > 0 {
		_ = cs.c.SetDeadline(time.Now().Add(deadline))
	}
	if _, err := cs.c.Write(reqBytes); err != nil {
		return err
	}
	line, err := cs.r.ReadSlice('\n')
	if err != nil {
		return err
	}
	if !bytes.Equal(line, wantStatus) {
		return fmt.Errorf("bad status: %q", string(line))
	}
	sawCT := false
	sawCL := false
	for {
		h, err := cs.r.ReadSlice('\n')
		if err != nil {
			return err
		}
		if len(h) == 2 && h[0] == '\r' && h[1] == '\n' {
			break
		}
		if len(h) >= 14 && strings.EqualFold(string(h[:13]), "content-type:") {
			val := strings.TrimSpace(string(h[13:]))
			if val != "text/plain" {
				return fmt.Errorf("bad content-type: %q", val)
			}
			sawCT = true
		} else if len(h) >= 16 && strings.EqualFold(string(h[:15]), "content-length:") {
			val := strings.TrimSpace(string(h[15:]))
			if val != "6" {
				return fmt.Errorf("bad content-length: %q", val)
			}
			sawCL = true
		}
	}
	if !sawCT || !sawCL {
		return fmt.Errorf("missing headers ct=%v cl=%v", sawCT, sawCL)
	}
	if _, err := io.ReadFull(cs.r, cs.buf[:6]); err != nil {
		return err
	}
	if !bytes.Equal(cs.buf[:6], wantBody) {
		return fmt.Errorf("bad body: %q", string(cs.buf[:6]))
	}
	return nil
}

func procCPUTicks(path string) int64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	s := string(b)
	rp := strings.LastIndexByte(s, ')')
	if rp < 0 || rp+2 >= len(s) {
		return 0
	}
	fields := strings.Fields(s[rp+2:])
	if len(fields) < 13 {
		return 0
	}
	ut, _ := strconv.ParseInt(fields[11], 10, 64)
	st, _ := strconv.ParseInt(fields[12], 10, 64)
	return ut + st
}

type procMem struct {
	rssKiB  int64
	hwmKiB  int64
	threads int64
}

func readProcStatus(pid int) procMem {
	var m procMem
	if pid <= 0 {
		return m
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				m.rssKiB, _ = strconv.ParseInt(f[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "VmHWM:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				m.hwmKiB, _ = strconv.ParseInt(f[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "Threads:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				m.threads, _ = strconv.ParseInt(f[1], 10, 64)
			}
		}
	}
	return m
}

type cpuSample struct {
	busy  [64]int64
	total [64]int64
	ncpu  int
}

func readAllCPUs() cpuSample {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSample{}
	}
	var s cpuSample
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "cpu") || len(line) < 4 || line[3] < '0' || line[3] > '9' {
			continue
		}
		f := strings.Fields(line)
		cid, err := strconv.Atoi(f[0][3:])
		if err != nil || cid < 0 || cid >= len(s.busy) {
			continue
		}
		var vals [10]int64
		n := 0
		for i := 1; i < len(f) && n < len(vals); i++ {
			vals[n], _ = strconv.ParseInt(f[i], 10, 64)
			n++
		}
		var tot int64
		for i := 0; i < n; i++ {
			tot += vals[i]
		}
		idle := vals[3]
		if n > 4 {
			idle += vals[4]
		}
		s.busy[cid] = tot - idle
		s.total[cid] = tot
		if cid+1 > s.ncpu {
			s.ncpu = cid + 1
		}
	}
	return s
}

func cpuSetPct(a, b cpuSample, cpus []int) float64 {
	var sum float64
	for _, c := range cpus {
		if c < 0 || c >= b.ncpu {
			continue
		}
		dt := b.total[c] - a.total[c]
		if dt > 0 {
			sum += float64(b.busy[c]-a.busy[c]) / float64(dt) * 100.0
		}
	}
	return sum
}

func parseCPUList(spec string) []int {
	if spec == "" {
		return nil
	}
	var out []int
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if dash := strings.IndexByte(part, '-'); dash >= 0 {
			lo, _ := strconv.Atoi(part[:dash])
			hi, _ := strconv.Atoi(part[dash+1:])
			for c := lo; c <= hi; c++ {
				out = append(out, c)
			}
		} else {
			c, _ := strconv.Atoi(part)
			out = append(out, c)
		}
	}
	return out
}

func foreignCPUs(ncpu int, srv, cli []int) []int {
	used := make([]bool, ncpu)
	for _, c := range srv {
		if c >= 0 && c < ncpu {
			used[c] = true
		}
	}
	for _, c := range cli {
		if c >= 0 && c < ncpu {
			used[c] = true
		}
	}
	var out []int
	for c := 0; c < ncpu; c++ {
		if !used[c] {
			out = append(out, c)
		}
	}
	return out
}

func pct(sorted []int64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return float64(sorted[idx]) / 1000.0 // us
}

func runKeepAlive(addr string, conns int, warmS, winS int, srvPID int, srvCPUs, sibCPUs, cliCPUs []int) {
	var (
		inWindow atomic.Bool
		stop     atomic.Bool
		count    atomic.Int64
		errs     atomic.Int64
		latMu    sync.Mutex
		allLats  []int64
		wg       sync.WaitGroup
		readyWg  sync.WaitGroup
	)
	readyWg.Add(conns)
	for i := 0; i < conns; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := net.DialTimeout("tcp4", addr, 5*time.Second)
			if err != nil {
				errs.Add(1)
				readyWg.Done()
				return
			}
			if tc, ok := c.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
			}
			defer c.Close()
			cs := &connState{c: c, r: bufio.NewReaderSize(c, 4096)}
			if err := doOne(cs, 5*time.Second); err != nil {
				errs.Add(1)
				readyWg.Done()
				return
			}
			readyWg.Done()
			lats := make([]int64, 0, 16384)
			for !stop.Load() {
				rec := inWindow.Load()
				var t0 time.Time
				if rec {
					t0 = time.Now()
				}
				if err := doOne(cs, 5*time.Second); err != nil {
					if !stop.Load() {
						errs.Add(1)
					}
					return
				}
				if rec {
					count.Add(1)
					if len(lats) < 200000 {
						lats = append(lats, time.Since(t0).Nanoseconds())
					}
				}
			}
			latMu.Lock()
			allLats = append(allLats, lats...)
			latMu.Unlock()
		}()
	}
	readyWg.Wait()
	time.Sleep(time.Duration(warmS) * time.Second)
	srvStatPath := fmt.Sprintf("/proc/%d/stat", srvPID)
	tStart := time.Now()
	cpu0 := procCPUTicks("/proc/self/stat")
	srvCPU0 := int64(0)
	if srvPID > 0 {
		srvCPU0 = procCPUTicks(srvStatPath)
	}
	sib0 := readAllCPUs()
	inWindow.Store(true)
	time.Sleep(time.Duration(winS) * time.Second)
	inWindow.Store(false)
	elapsed := time.Since(tStart).Seconds()
	cpu1 := procCPUTicks("/proc/self/stat")
	srvCPU1 := int64(0)
	if srvPID > 0 {
		srvCPU1 = procCPUTicks(srvStatPath)
	}
	sib1 := readAllCPUs()
	mem := readProcStatus(srvPID)
	stop.Store(true)
	wg.Wait()

	sort.Slice(allLats, func(i, j int) bool { return allLats[i] < allLats[j] })
	n := count.Load()
	rps := float64(n) / elapsed
	clientCPUPct := (float64(cpu1-cpu0) / 100.0) / elapsed * 100.0
	srvCPUPct := (float64(srvCPU1-srvCPU0) / 100.0) / elapsed * 100.0
	srvUS := 0.0
	if n > 0 {
		srvUS = (float64(srvCPU1-srvCPU0) / 100.0) * 1e6 / float64(n)
	}
	sibP := cpuSetPct(sib0, sib1, sibCPUs)
	forP := cpuSetPct(sib0, sib1, foreignCPUs(sib1.ncpu, srvCPUs, cliCPUs))
	fmt.Printf("mode=keepalive conns=%d reqs=%d rps=%.1f p50_us=%.1f p99_us=%.1f p999_us=%.1f srv_cpu_us=%.2f srv_cpu_pct=%.1f client_cpu_pct=%.1f rss_kib=%d hwm_kib=%d threads=%d sibling_pct=%.1f foreign_pct=%.1f errors=%d\n",
		conns, n, rps, pct(allLats, 0.50), pct(allLats, 0.99), pct(allLats, 0.999),
		srvUS, srvCPUPct, clientCPUPct, mem.rssKiB, mem.hwmKiB, mem.threads, sibP, forP, errs.Load())
	if n == 0 {
		os.Exit(1)
	}
}

func runWaiting(addr string, target int, winS int, handshakeS int, srvPID int, srvCPUs, sibCPUs, cliCPUs []int) {
	var (
		servedMu  sync.Mutex
		served    []*connState
		failed    atomic.Int64
		openWg    sync.WaitGroup
		sem       = make(chan struct{}, 4096)
		hsTimeout = time.Duration(handshakeS) * time.Second
	)
	for i := 0; i < target; i++ {
		openWg.Add(1)
		sem <- struct{}{}
		go func() {
			defer openWg.Done()
			defer func() { <-sem }()
			c, err := net.DialTimeout("tcp4", addr, hsTimeout)
			if err != nil {
				failed.Add(1)
				return
			}
			if tc, ok := c.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
			}
			cs := &connState{c: c, r: bufio.NewReaderSize(c, 512)}
			if err := doOne(cs, hsTimeout); err != nil {
				_ = c.Close()
				failed.Add(1)
				return
			}
			_ = c.SetDeadline(time.Time{})
			servedMu.Lock()
			served = append(served, cs)
			servedMu.Unlock()
		}()
	}
	openWg.Wait()
	nServed := len(served)
	if nServed == 0 {
		mem := readProcStatus(srvPID)
		fmt.Printf("mode=waiting target=%d served=0 failed=%d reqs=0 rps=0.0 p50_us=0.0 p99_us=0.0 p999_us=0.0 srv_cpu_us=0.00 srv_cpu_pct=0.0 client_cpu_pct=0.0 rss_kib=%d hwm_kib=%d threads=%d sibling_pct=0.0 foreign_pct=0.0 errors=%d\n",
			target, failed.Load(), mem.rssKiB, mem.hwmKiB, mem.threads, failed.Load())
		os.Exit(1)
	}

	// Keep all nServed connections open; each sends 1 GET / per second on a staggered phase
	// during winS seconds (~99.9% idle/waiting at any instant).
	var (
		count   atomic.Int64
		errs    atomic.Int64
		latMu   sync.Mutex
		allLats []int64
		wg      sync.WaitGroup
	)
	srvStatPath := fmt.Sprintf("/proc/%d/stat", srvPID)
	tStart := time.Now()
	tEnd := tStart.Add(time.Duration(winS) * time.Second)
	cpu0 := procCPUTicks("/proc/self/stat")
	srvCPU0 := int64(0)
	if srvPID > 0 {
		srvCPU0 = procCPUTicks(srvStatPath)
	}
	sib0 := readAllCPUs()

	workers := 64
	if nServed < workers {
		workers = nServed
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(wid int) {
			defer wg.Done()
			lats := make([]int64, 0, 2048)
			var mine []*connState
			for idx := wid; idx < nServed; idx += workers {
				mine = append(mine, served[idx])
			}
			period := time.Second
			for round := 0; ; round++ {
				base := tStart.Add(time.Duration(round) * period)
				if !base.Before(tEnd) {
					break
				}
				for j, cs := range mine {
					due := base.Add(time.Duration(int64(period) * int64(j*workers+wid) / int64(nServed)))
					if !due.Before(tEnd) {
						break
					}
					if sleep := time.Until(due); sleep > 0 {
						time.Sleep(sleep)
					}
					t0 := time.Now()
					if err := doOne(cs, 5*time.Second); err != nil {
						errs.Add(1)
						continue
					}
					count.Add(1)
					lats = append(lats, time.Since(t0).Nanoseconds())
				}
			}
			latMu.Lock()
			allLats = append(allLats, lats...)
			latMu.Unlock()
		}(w)
	}
	wg.Wait()
	elapsed := time.Since(tStart).Seconds()
	cpu1 := procCPUTicks("/proc/self/stat")
	srvCPU1 := int64(0)
	if srvPID > 0 {
		srvCPU1 = procCPUTicks(srvStatPath)
	}
	sib1 := readAllCPUs()
	// Sample RSS/HWM/Threads while all nServed connections are STILL OPEN.
	mem := readProcStatus(srvPID)

	for _, cs := range served {
		_ = cs.c.Close()
	}

	sort.Slice(allLats, func(i, j int) bool { return allLats[i] < allLats[j] })
	n := count.Load()
	rps := float64(n) / elapsed
	clientCPUPct := (float64(cpu1-cpu0) / 100.0) / elapsed * 100.0
	srvCPUPct := (float64(srvCPU1-srvCPU0) / 100.0) / elapsed * 100.0
	srvUS := 0.0
	if n > 0 {
		srvUS = (float64(srvCPU1-srvCPU0) / 100.0) * 1e6 / float64(n)
	}
	sibP := cpuSetPct(sib0, sib1, sibCPUs)
	forP := cpuSetPct(sib0, sib1, foreignCPUs(sib1.ncpu, srvCPUs, cliCPUs))
	fmt.Printf("mode=waiting target=%d served=%d failed=%d reqs=%d rps=%.1f p50_us=%.1f p99_us=%.1f p999_us=%.1f srv_cpu_us=%.2f srv_cpu_pct=%.1f client_cpu_pct=%.1f rss_kib=%d hwm_kib=%d threads=%d sibling_pct=%.1f foreign_pct=%.1f errors=%d\n",
		target, nServed, failed.Load(), n, rps, pct(allLats, 0.50), pct(allLats, 0.99), pct(allLats, 0.999),
		srvUS, srvCPUPct, clientCPUPct, mem.rssKiB, mem.hwmKiB, mem.threads, sibP, forP, errs.Load())
	if n == 0 {
		os.Exit(1)
	}
}

func main() {
	mode := flag.String("mode", "keepalive", "keepalive or waiting")
	addr := flag.String("addr", "127.0.0.1:8080", "server host:port")
	conns := flag.Int("conns", 64, "connection count")
	warm := flag.Int("warm", 3, "warmup seconds (keepalive)")
	win := flag.Int("win", 10, "window seconds")
	hs := flag.Int("handshake", 5, "handshake timeout seconds (waiting)")
	srvPID := flag.Int("server-pid", 0, "server PID for exact in-window CPU and RSS sampling")
	srvCPUsFlag := flag.String("srv-cpus", "2", "server CPU list")
	sibCPUsFlag := flag.String("sib-cpus", "18", "sibling CPU list")
	cliCPUsFlag := flag.String("cli-cpus", "8-15,24-31", "client CPU list")
	flag.Parse()

	srvCPUs := parseCPUList(*srvCPUsFlag)
	sibCPUs := parseCPUList(*sibCPUsFlag)
	cliCPUs := parseCPUList(*cliCPUsFlag)

	switch *mode {
	case "keepalive":
		runKeepAlive(*addr, *conns, *warm, *win, *srvPID, srvCPUs, sibCPUs, cliCPUs)
	case "waiting":
		runWaiting(*addr, *conns, *win, *hs, *srvPID, srvCPUs, sibCPUs, cliCPUs)
	default:
		fmt.Fprintf(os.Stderr, "unknown mode: %s\n", *mode)
		os.Exit(2)
	}
}
