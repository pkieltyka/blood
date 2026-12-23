//go:debug default=go1.27
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"time"
)

const (
	reqSize      = 32
	kindEcho     = 0
	kindWait     = 1
	kindDownload = 2
	kindRecord   = 3
	maxChunk     = 65536
	maxSleepMS   = uint64(math.MaxInt64 / int64(time.Millisecond))
)

var downloadBuf [maxChunk]byte

func init() {
	for i := range downloadBuf {
		downloadBuf[i] = byte((i * 131) & 255)
	}
}

func handleConn(conn net.Conn) {
	defer conn.Close()
	var req [reqSize]byte
	var rec []byte
	for {
		if _, err := io.ReadFull(conn, req[:]); err != nil {
			return
		}
		switch req[0] {
		case kindEcho:
			if _, err := conn.Write(req[:]); err != nil {
				return
			}
		case kindWait:
			ms := binary.LittleEndian.Uint64(req[8:16])
			if ms > maxSleepMS {
				return
			}
			if ms > 0 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
			if _, err := conn.Write(req[:]); err != nil {
				return
			}
		case kindDownload:
			chunk := uint64(binary.LittleEndian.Uint32(req[4:8]))
			if chunk == 0 || chunk > maxChunk {
				return
			}
			rem := binary.LittleEndian.Uint64(req[8:16])
			for rem > 0 {
				n := chunk
				if rem < n {
					n = rem
				}
				if _, err := conn.Write(downloadBuf[:n]); err != nil {
					return
				}
				rem -= n
			}
		case kindRecord:
			n := binary.LittleEndian.Uint64(req[8:16])
			if n == 0 || n > maxChunk {
				return
			}
			if uint64(cap(rec)) < reqSize+n {
				rec = make([]byte, reqSize+n)
			}
			rec = rec[:reqSize+n]
			copy(rec, req[:])
			if _, err := io.ReadFull(conn, rec[reqSize:]); err != nil {
				return
			}
			if _, err := conn.Write(rec); err != nil {
				return
			}
		default:
			return
		}
	}
}

func main() {
	host := flag.String("host", "127.0.0.1", "IPv4 loopback address to listen on")
	port := flag.Int("port", 18900, "TCP port to listen on")
	flag.Parse()
	if *port < 0 || *port > 65535 {
		os.Exit(2)
	}
	ip := net.ParseIP(*host)
	if ip == nil || ip.To4() == nil || !ip.IsLoopback() {
		os.Exit(2)
	}

	lc := net.ListenConfig{KeepAlive: -1}
	lc.SetMultipathTCP(false)
	ln, err := lc.Listen(context.Background(), "tcp4", fmt.Sprintf("%s:%d", ip.To4().String(), *port))
	if err != nil {
		os.Exit(1)
	}
	defer ln.Close()

	fmt.Fprintln(os.Stderr, "ready")

	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleConn(conn)
	}
}
