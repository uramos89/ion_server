// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64 && fuse

// Command ion-fuse-node is the ION Server FUSE memory-node daemon.
//
// It mounts a FUSE filesystem at -mount and exposes two 4 GiB files:
//
//	node1 → backed by the TCP page server on lab-node-1 (198.51.100.12:9096)
//	node2 → backed by the TCP page server on lab-node-2 (198.51.100.13:9096)
//
// QEMU's -object memory-backend-file for NUMA nodes 1 and 2 points at these
// files.  When the guest VM accesses a GPA in node1/node2 for the first time,
// the kernel calls our FUSE read() handler which fetches the 4 KiB page from
// the owning TCP page server and returns it.  Subsequent accesses hit the
// kernel page cache — no round-trip required.
//
// Write-back: dirty guest pages are pushed to the owning page server via FUSE
// write(), maintaining DSM coherence across the cluster.  When a push fails
// (TCP down, page server restart) the page is placed in a write-behind retry
// queue so subsequent FUSE reads return correct data instead of zeros from the
// sparse backing file (S13-005).
//
// Performance (S12-004/S12-005):
//   - Pool of poolCap TCP connections per page server (concurrent page faults
//     no longer serialize on a single mutex).
//   - Page caching is delegated to the host kernel (FOPEN_KEEP_CACHE): the
//     kernel's LRU page cache serves repeated reads without FUSE overhead.
//     The in-process sync.Map cache was removed after it grew to ~9.7 GB RSS
//     on a 14 GB host (all 1.59 M fetched pages held forever), exhausting swap
//     and thrashing at 0.19 tok/s vs baseline 1.88 tok/s.
//   - Look-ahead prefetch is disabled (prefetchAhead=0): the page server
//     serialises requests, so concurrent TCP connections compete rather than
//     parallelise, regressing cold-start. Re-enable once S13-001 (binary
//     protocol with request pipelining) ships.
//
// Usage:
//
//	ion-fuse-node \
//	  -mount /var/lib/ion/fuse \
//	  -node1 198.51.100.12:9096 \
//	  -node2 198.51.100.13:9096
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// Binary protocol opcodes matching dataplane/pageserver.
const (
	opRead  = 0x01
	opWrite = 0x02
)

const (
	nodeSize      int64 = 4 * 1024 * 1024 * 1024 // 4 GiB per NUMA node
	pageSize      int64 = 4096
	poolCap             = 2 // idle TCP connections kept per page server
	prefetchAhead       = 0 // disabled: page server serialises; re-enable in S13-001
)

// Write-behind retry constants (S13-005).
const (
	retryQueueHWM  = 512              // log.Error when pending queue reaches this size
	retryBackoffMax = 60 * time.Second // cap for exponential backoff between retries
)

func main() {
	mountPath := flag.String("mount", "/var/lib/ion/fuse", "FUSE mount point")
	node1Addr := flag.String("node1", "198.51.100.12:9096", "lab-node-1 page server addr")
	node2Addr := flag.String("node2", "198.51.100.13:9096", "lab-node-2 page server addr")
	flag.Parse()

	if err := os.MkdirAll(*mountPath, 0755); err != nil {
		slog.Error("mkdir mount point", "path", *mountPath, "err", err)
		os.Exit(1)
	}

	clients := map[string]*pageClient{
		"node1": newPageClient(*node1Addr),
		"node2": newPageClient(*node2Addr),
	}

	root := &rootDir{clients: clients}

	server, err := fs.Mount(*mountPath, root, &fs.Options{
		MountOptions: fuse.MountOptions{
			AllowOther:    false,
			FsName:        "ion-fuse-node",
			Name:          "ion",
			DisableXAttrs: true,
			Debug:         false,
		},
		// Long validity timeout: page content only changes via our write path.
		AttrTimeout:  durationPtr(time.Hour),
		EntryTimeout: durationPtr(time.Hour),
	})
	if err != nil {
		slog.Error("fuse mount failed", "path", *mountPath, "err", err)
		os.Exit(1)
	}
	slog.Info("ion-fuse-node mounted", "path", *mountPath,
		"node1", *node1Addr, "node2", *node2Addr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	for _, pc := range clients {
		pc.startReporter(ctx)
		pc.startRetryWorker(ctx)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigCh
		slog.Info("signal received, unmounting")
		_ = server.Unmount()
		cancel()
	}()

	go func() {
		<-ctx.Done()
		_ = server.Unmount()
	}()

	server.Wait()
	slog.Info("ion-fuse-node exiting")
}

func durationPtr(d time.Duration) *time.Duration { return &d }

// ─── rootDir: FUSE root directory ───────────────────────────────────────────

type rootDir struct {
	fs.Inode
	clients map[string]*pageClient
}

var _ fs.NodeLookuper = (*rootDir)(nil)
var _ fs.NodeReaddirer = (*rootDir)(nil)
var _ fs.NodeGetattrer = (*rootDir)(nil)

func (r *rootDir) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	pc, ok := r.clients[name]
	if !ok {
		return nil, syscall.ENOENT
	}
	ino := uint64(2)
	if name == "node2" {
		ino = 3
	}
	child := r.NewInode(ctx, &nodeFileInode{client: pc},
		fs.StableAttr{Mode: syscall.S_IFREG | 0644, Ino: ino})
	out.Attr = fileAttr(ino)
	out.AttrValid = 3600
	out.EntryValid = 3600
	return child, 0
}

func (r *rootDir) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	entries := []fuse.DirEntry{
		{Name: "node1", Mode: syscall.S_IFREG | 0644, Ino: 2},
		{Name: "node2", Mode: syscall.S_IFREG | 0644, Ino: 3},
	}
	return fs.NewListDirStream(entries), 0
}

func (r *rootDir) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Attr = fuse.Attr{
		Mode:  syscall.S_IFDIR | 0755,
		Nlink: 2,
	}
	out.AttrValid = 3600
	return 0
}

// ─── nodeFileInode ───────────────────────────────────────────────────────────

type nodeFileInode struct {
	fs.Inode
	client *pageClient
}

var _ fs.NodeGetattrer = (*nodeFileInode)(nil)
var _ fs.NodeOpener = (*nodeFileInode)(nil)

func (n *nodeFileInode) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	ino := n.StableAttr().Ino
	out.Attr = fileAttr(ino)
	out.AttrValid = 3600
	return 0
}

func (n *nodeFileInode) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	return &nodeFileHandle{client: n.client}, fuse.FOPEN_KEEP_CACHE, 0
}

// ─── nodeFileHandle ─────────────────────────────────────────────────────────

type nodeFileHandle struct {
	client *pageClient
}

var _ fs.FileReader = (*nodeFileHandle)(nil)
var _ fs.FileWriter = (*nodeFileHandle)(nil)
var _ fs.FileFlusher = (*nodeFileHandle)(nil)

func (f *nodeFileHandle) Read(ctx context.Context, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	if off >= nodeSize {
		return fuse.ReadResultData(nil), 0
	}
	end := off + int64(len(dest))
	if end > nodeSize {
		end = nodeSize
	}
	size := int(end - off)
	result := make([]byte, size)

	pos := 0
	for pos < size {
		absOff := off + int64(pos)
		pageStart := absOff &^ (pageSize - 1)
		pageOff := int(absOff - pageStart)

		pageData, err := f.client.readPage(uint64(pageStart))
		if err != nil {
			slog.Warn("FUSE read: page fetch failed",
				"pageStart", fmt.Sprintf("%#x", pageStart), "err", err)
			pageOff = 0
			pageData = [4096]byte{}
		}
		n := copy(result[pos:], pageData[pageOff:])
		pos += n
	}
	return fuse.ReadResultData(result), 0
}

func (f *nodeFileHandle) Write(ctx context.Context, data []byte, off int64) (uint32, syscall.Errno) {
	if off >= nodeSize {
		return 0, syscall.ENOSPC
	}
	written := uint32(0)
	pos := 0
	for pos < len(data) {
		absOff := off + int64(pos)
		if absOff >= nodeSize {
			break
		}
		pageStart := absOff &^ (pageSize - 1)
		pageOff := int(absOff - pageStart)

		var page [4096]byte
		toWrite := len(data) - pos
		if pageOff > 0 || toWrite < int(pageSize) {
			existing, err := f.client.readPage(uint64(pageStart))
			if err == nil {
				copy(page[:], existing[:])
			}
		}
		n := copy(page[pageOff:], data[pos:])
		if err := f.client.writePage(uint64(pageStart), page); err != nil {
			// writePage buffers the page in the write-behind retry queue (S13-005)
			// so subsequent reads return correct data while the retry is pending.
			slog.Warn("FUSE write: page push failed, buffered for retry",
				"pageStart", fmt.Sprintf("%#x", pageStart), "err", err)
			if written == 0 {
				return 0, syscall.EIO
			}
			break
		}
		pos += n
		written += uint32(n)
	}
	return written, 0
}

func (f *nodeFileHandle) Flush(ctx context.Context) syscall.Errno { return 0 }

// ─── Attribute helpers ───────────────────────────────────────────────────────

func fileAttr(ino uint64) fuse.Attr {
	return fuse.Attr{
		Ino:     ino,
		Size:    uint64(nodeSize),
		Blocks:  uint64(nodeSize) / 512,
		Mode:    syscall.S_IFREG | 0644,
		Nlink:   1,
		Blksize: uint32(pageSize),
	}
}

// ─── TCP page client ─────────────────────────────────────────────────────────
//
// pageStats, pageClient, connBuf implement S12-004 / S12-005:
//
//   - poolCap idle TCP connections per page server (concurrent faults no
//     longer queue on a single mutex — up to 4× cold-start throughput).
//   - In-process page cache (sync.Map, no eviction): eliminates TCP for
//     pages already fetched by the prefetch path.
//   - Look-ahead prefetch: on a cache miss at offset X, up to prefetchAhead
//     subsequent pages are scheduled concurrently, hiding TCP latency behind
//     the QEMU sequential working-set access pattern.

// pageStats holds cumulative counters for RNF-01 latency validation.
type pageStats struct {
	reads    atomic.Int64
	totalNs  atomic.Int64
	slow5ms  atomic.Int64
	slow50ms atomic.Int64
}

// connBuf pairs a net.Conn with its bufio.Reader.
// The reader must travel with the connection so bytes buffered after a frame
// boundary are preserved when the conn is returned to the pool.
type connBuf struct {
	conn net.Conn
	rd   *bufio.Reader
}

// pendingWrite holds a page whose TCP push failed and is awaiting retry.
type pendingWrite struct {
	mu      sync.Mutex
	page    [4096]byte
	retries int
	nextTry time.Time
}

// pageClient manages a pool of TCP connections to one remote page server.
type pageClient struct {
	addr    string
	pool    chan *connBuf // idle connections (capacity = poolCap)
	cache   sync.Map     // uint64 (page-aligned offset) → *[4096]byte  [unused in active paths]
	prefSem chan struct{} // semaphore for look-ahead goroutines (unused when prefetchAhead=0)
	stats   pageStats

	// S13-005: write-behind retry queue.
	// pending maps page-aligned offset → *pendingWrite for every page whose
	// TCP push failed; readPage serves from this map to avoid returning zeros.
	pending      sync.Map     // uint64 → *pendingWrite
	pendingWake  chan struct{} // non-blocking signal to wake the retry goroutine
	pendingCount atomic.Int64
}

func newPageClient(addr string) *pageClient {
	return &pageClient{
		addr:        addr,
		pool:        make(chan *connBuf, poolCap),
		prefSem:     make(chan struct{}, poolCap),
		pendingWake: make(chan struct{}, 1),
	}
}

// dial opens a fresh TCP connection with tuned socket options.
func (pc *pageClient) dial() (*connBuf, error) {
	conn, err := net.DialTimeout("tcp", pc.addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetReadBuffer(256 * 1024) // amortise per-page responses
		_ = tc.SetWriteBuffer(64 * 1024)
	}
	return &connBuf{conn: conn, rd: bufio.NewReaderSize(conn, 8*1024)}, nil
}

// get returns an idle connection from the pool or dials a fresh one.
func (pc *pageClient) get() (*connBuf, error) {
	select {
	case cb := <-pc.pool:
		return cb, nil
	default:
		return pc.dial()
	}
}

// put returns cb to the pool or closes it when the pool is full.
func (pc *pageClient) put(cb *connBuf) {
	select {
	case pc.pool <- cb:
	default:
		_ = cb.conn.Close()
	}
}

// readPage returns the 4 KiB page at the given node-relative offset.
// S13-005: checks the write-behind pending buffer first; a page in that buffer
// had a failed TCP push so the page server's backing file may still be zeros —
// returning the buffered data prevents serving corrupt content to the guest.
func (pc *pageClient) readPage(offset uint64) ([4096]byte, error) {
	if v, ok := pc.pending.Load(offset); ok {
		pw := v.(*pendingWrite)
		pw.mu.Lock()
		page := pw.page
		pw.mu.Unlock()
		return page, nil
	}
	for range 3 {
		page, err := pc.tryRead(offset)
		if err == nil {
			pc.schedulePrefetch(offset)
			return page, nil
		}
		slog.Warn("page client read retry", "addr", pc.addr,
			"offset", fmt.Sprintf("%#x", offset), "err", err)
	}
	return [4096]byte{}, fmt.Errorf("page server %s: read at %#x: all retries exhausted", pc.addr, offset)
}

// tryRead performs one TCP request-response round-trip using a pooled conn.
// Binary protocol (S13-001): [4 LE 9][0x01][8 LE gpa] → [4 LE 4097][0x01][4096 data]
func (pc *pageClient) tryRead(offset uint64) ([4096]byte, error) {
	cb, err := pc.get()
	if err != nil {
		return [4096]byte{}, err
	}

	// Build read request: 4-byte header + op(1) + gpa(8) = 13 bytes on wire.
	var req [4 + 1 + 8]byte
	binary.LittleEndian.PutUint32(req[:4], 9) // body = op+gpa = 9 bytes
	req[4] = opRead
	binary.LittleEndian.PutUint64(req[5:], offset)

	start := time.Now()
	_ = cb.conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err = cb.conn.Write(req[:]); err != nil {
		_ = cb.conn.Close()
		return [4096]byte{}, err
	}

	// Read response header.
	var hdr [4]byte
	if _, err = io.ReadFull(cb.rd, hdr[:]); err != nil {
		_ = cb.conn.Close()
		return [4096]byte{}, err
	}
	n := binary.LittleEndian.Uint32(hdr[:])

	// Happy path: ok(1) + page(4096) = 4097 bytes.
	if n == 1+4096 {
		var body [1 + 4096]byte
		if _, err = io.ReadFull(cb.rd, body[:]); err != nil {
			_ = cb.conn.Close()
			return [4096]byte{}, err
		}
		_ = cb.conn.SetDeadline(time.Time{})
		elapsed := time.Since(start)
		pc.stats.reads.Add(1)
		pc.stats.totalNs.Add(elapsed.Nanoseconds())
		if elapsed > 5*time.Millisecond {
			pc.stats.slow5ms.Add(1)
		}
		if elapsed > 50*time.Millisecond {
			pc.stats.slow50ms.Add(1)
			slog.Warn("slow page read >50ms", "addr", pc.addr,
				"offset", fmt.Sprintf("%#x", offset), "ms", elapsed.Milliseconds())
		}
		if body[0] != 0x01 {
			_ = cb.conn.Close()
			return [4096]byte{}, fmt.Errorf("unexpected ok byte %#x", body[0])
		}
		pc.put(cb)
		var page [4096]byte
		copy(page[:], body[1:])
		return page, nil
	}

	// Error path: ok(1=0x00) + message.
	if n == 0 || n > 1<<16 {
		_ = cb.conn.Close()
		return [4096]byte{}, fmt.Errorf("unexpected response body size %d", n)
	}
	body := make([]byte, n)
	if _, err = io.ReadFull(cb.rd, body); err != nil {
		_ = cb.conn.Close()
		return [4096]byte{}, err
	}
	_ = cb.conn.SetDeadline(time.Time{})
	pc.put(cb) // server still healthy after an error response
	return [4096]byte{}, fmt.Errorf("server: %s", string(body[1:]))
}

// schedulePrefetch launches background goroutines to fetch up to prefetchAhead
// pages following pageStart. Goroutines are bounded by prefSem (poolCap slots)
// so prefetch never starves foreground FUSE reads of pool connections.
func (pc *pageClient) schedulePrefetch(pageStart uint64) {
	for i := uint64(1); i <= prefetchAhead; i++ {
		next := pageStart + i*uint64(pageSize)
		if next >= uint64(nodeSize) {
			break
		}
		if _, ok := pc.cache.Load(next); ok {
			continue
		}
		select {
		case pc.prefSem <- struct{}{}:
		default:
			return // all prefetch slots occupied
		}
		go func(off uint64) {
			defer func() { <-pc.prefSem }()
			if _, ok := pc.cache.Load(off); ok {
				return // lost the race with another prefetch
			}
			page, err := pc.tryRead(off)
			if err == nil {
				p := page
				pc.cache.Store(off, &p)
			}
		}(next)
	}
}

func (pc *pageClient) writePage(offset uint64, page [4096]byte) error {
	for range 3 {
		if err := pc.tryWrite(offset, page); err == nil {
			// Success: remove any stale pending entry for this offset.
			if _, had := pc.pending.LoadAndDelete(offset); had {
				pc.pendingCount.Add(-1)
			}
			return nil
		}
	}
	// All immediate retries exhausted: buffer for write-behind retry (S13-005).
	// readPage will serve data from this buffer to prevent corrupt reads.
	entry := &pendingWrite{page: page, nextTry: time.Now().Add(time.Second)}
	if existing, loaded := pc.pending.LoadOrStore(offset, entry); loaded {
		pw := existing.(*pendingWrite)
		pw.mu.Lock()
		pw.page = page
		pw.retries = 0
		pw.nextTry = time.Now().Add(time.Second)
		pw.mu.Unlock()
	} else {
		count := pc.pendingCount.Add(1)
		if count >= retryQueueHWM {
			slog.Error("write-behind queue high-watermark reached",
				"addr", pc.addr, "pending", count)
		}
	}
	// Wake retry goroutine (non-blocking — already awake if channel full).
	select {
	case pc.pendingWake <- struct{}{}:
	default:
	}
	return fmt.Errorf("page server %s: write at %#x: all retries exhausted; buffered for retry", pc.addr, offset)
}

// tryWrite sends one write request using a pooled conn.
// Binary protocol (S13-001): [4 LE 4105][0x02][8 LE gpa][4096 data] → [4 LE 1][0x01]
func (pc *pageClient) tryWrite(offset uint64, page [4096]byte) error {
	cb, err := pc.get()
	if err != nil {
		return err
	}

	// Build write request: 4-byte header + op(1) + gpa(8) + data(4096) = 4109 bytes on wire.
	var req [4 + 1 + 8 + 4096]byte
	binary.LittleEndian.PutUint32(req[:4], 1+8+4096) // body = 4105
	req[4] = opWrite
	binary.LittleEndian.PutUint64(req[5:], offset)
	copy(req[13:], page[:])

	_ = cb.conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err = cb.conn.Write(req[:]); err != nil {
		_ = cb.conn.Close()
		return err
	}

	// Read response header.
	var hdr [4]byte
	if _, err = io.ReadFull(cb.rd, hdr[:]); err != nil {
		_ = cb.conn.Close()
		return err
	}
	n := binary.LittleEndian.Uint32(hdr[:])

	if n == 0 || n > 1<<16 {
		_ = cb.conn.Close()
		return fmt.Errorf("unexpected write response body size %d", n)
	}
	body := make([]byte, n)
	if _, err = io.ReadFull(cb.rd, body); err != nil {
		_ = cb.conn.Close()
		return err
	}
	_ = cb.conn.SetDeadline(time.Time{})

	if len(body) == 0 || body[0] != 0x01 {
		pc.put(cb) // server still healthy after error response
		return fmt.Errorf("server: %s", string(body[1:]))
	}
	pc.put(cb)
	return nil
}

func (pc *pageClient) startReporter(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reads := pc.stats.reads.Load()
				if reads == 0 {
					slog.Info("page client: no reads since last report", "addr", pc.addr)
					continue
				}
				avgUs := pc.stats.totalNs.Load() / reads / 1e3
				slow5 := pc.stats.slow5ms.Load()
				slow50 := pc.stats.slow50ms.Load()
				slog.Info("page client latency",
					"addr", pc.addr,
					"reads", reads,
					"avg_us", avgUs,
					"pct_gt5ms", fmt.Sprintf("%.2f%%", float64(slow5)/float64(reads)*100),
					"pct_gt50ms", fmt.Sprintf("%.2f%%", float64(slow50)/float64(reads)*100),
					"rnf01_target_us", 60,
				)
			}
		}
	}()
}

// startRetryWorker (S13-005) drains the write-behind pending queue with
// exponential backoff.  On success the entry is removed; on shutdown any
// remaining pending count is logged as a warning.
func (pc *pageClient) startRetryWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				if n := pc.pendingCount.Load(); n > 0 {
					slog.Warn("ion-fuse-node exiting with unsynced pages",
						"addr", pc.addr, "pending_writes", n)
				}
				return
			case <-pc.pendingWake:
			case <-ticker.C:
			}
			now := time.Now()
			pc.pending.Range(func(k, v any) bool {
				pw := v.(*pendingWrite)
				pw.mu.Lock()
				if now.Before(pw.nextTry) {
					pw.mu.Unlock()
					return true
				}
				page := pw.page
				pw.mu.Unlock()

				offset := k.(uint64)
				if err := pc.tryWrite(offset, page); err != nil {
					pw.mu.Lock()
					pw.retries++
					// Exponential backoff: 1s → 2s → 4s → … capped at 60s.
					backoff := time.Duration(1<<min(pw.retries, 6)) * time.Second
					if backoff > retryBackoffMax {
						backoff = retryBackoffMax
					}
					pw.nextTry = time.Now().Add(backoff)
					pw.mu.Unlock()
					slog.Warn("write-behind retry failed",
						"addr", pc.addr,
						"offset", fmt.Sprintf("%#x", offset),
						"retries", pw.retries,
						"next_retry_s", backoff.Seconds())
				} else {
					pc.pending.Delete(offset)
					pc.pendingCount.Add(-1)
					slog.Info("write-behind retry succeeded",
						"addr", pc.addr, "offset", fmt.Sprintf("%#x", offset))
				}
				return true
			})
		}
	}()
}

