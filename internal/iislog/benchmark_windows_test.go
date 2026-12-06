package iislog

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func init() {
	benchmarkCPUClock = func(t testing.TB) time.Duration {
		t.Helper()
		handle, err := syscall.GetCurrentProcess()
		if err != nil {
			t.Fatal(err)
		}
		var created, exited, kernel, user syscall.Filetime
		if err := syscall.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
			t.Fatal(err)
		}
		ticks := func(ft syscall.Filetime) uint64 { return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime) }
		return time.Duration(ticks(kernel)+ticks(user)) * 100 * time.Nanosecond //nolint:gosec // 100ns ticks of CPU time: far below MaxInt64
	}
}

// BenchmarkColdRound exercises the regular buffered reader on the first read
// after appending a 4 MiB tail with unbuffered, write-through fixture I/O.
// Run with -benchtime=1x to keep every reported operation a first read.
func BenchmarkColdRound(b *testing.B) {
	if b.N != 1 {
		b.Skip("use -benchtime=1x for one cold-tail read")
	}
	const (
		noBuffering  = 0x20000000 // FILE_FLAG_NO_BUFFERING
		writeThrough = 0x80000000 // FILE_FLAG_WRITE_THROUGH
		alignment    = 64 << 10
		blockBytes   = 1 << 20
		fileMiB      = 200
	)
	folder := b.TempDir()
	name, err := syscall.UTF16PtrFromString(filepath.Join(folder, dayOne))
	if err != nil {
		b.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.CREATE_NEW, noBuffering|writeThrough, 0)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = syscall.CloseHandle(handle) })
	scratch := make([]byte, blockBytes+alignment-1)
	misaligned := uintptr(unsafe.Pointer(&scratch[0])) % alignment //nolint:gosec // only the address is read, to align the buffer
	start := (alignment - misaligned) % alignment
	block := scratch[start : start+blockBytes]
	oneRow := requestLine(0, 0)
	copy(block, strings.Repeat(oneRow, blockBytes/benchLineBytes))
	declaration := benchHeader + "#" + strings.Repeat(" ", benchLineBytes-len(benchHeader)-3) + "\r\n"
	historyMiB := fileMiB - RoundByteCap/blockBytes
	for i := 0; i < historyMiB; i++ {
		if i == 0 {
			copy(block, declaration)
		}
		if i == historyMiB-1 {
			copy(block[blockBytes-benchLineBytes:], declaration)
		}
		writeFixtureBlock(b, handle, block)
		if i == 0 {
			copy(block, oneRow)
		}
	}
	copy(block[blockBytes-benchLineBytes:], oneRow)
	r := newTestReader(b, folder)
	if got := round(b, r); got.BytesRead != 2*probeBytes || got.Requests != 0 || got.BehindBytes != 0 || got.Markers != 0 {
		b.Fatalf("attach scanned past its layout probes: %+v", got)
	}
	for i := 0; i < RoundByteCap/blockBytes; i++ {
		writeFixtureBlock(b, handle, block)
	}
	b.ReportAllocs()
	b.ResetTimer()
	before := cpuClock(b)
	got, err := r.ReadRound()
	cpu := cpuClock(b) - before
	b.StopTimer()
	if err != nil || got.BytesRead != RoundByteCap || got.Requests != RoundByteCap/benchLineBytes || got.LinesSkipped != 0 || got.BehindBytes != 0 {
		b.Fatalf("cold tail: %+v, %v", got, err)
	}
	reportReadCost(b, got.BytesRead, cpu)
}

func writeFixtureBlock(b *testing.B, handle syscall.Handle, block []byte) {
	b.Helper()
	var written uint32
	if err := syscall.WriteFile(handle, block, &written, nil); err != nil || int(written) != len(block) {
		b.Fatalf("unbuffered write: %d bytes, %v", written, err)
	}
}
