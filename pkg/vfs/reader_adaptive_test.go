package vfs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func newAdaptiveTestReader() *fileReader {
	r := &dataReader{
		blockSize:        4 << 20,
		readAheadMax:     12 * (4 << 20),
		readAheadTotal:   300 << 20,
		adaptivePrefetch: true,
	}
	return &fileReader{r: r}
}

func applyAdaptiveRead(f *fileReader, ses *session, off, size uint64) uint64 {
	block := &frange{off: off, len: size}
	prevLastOffset := ses.lastOffset
	if ses.total == 0 {
		ses.total = block.len
	} else if block.end() > prevLastOffset {
		ses.total += block.end() - prevLastOffset
	}
	readahead := f.updateAdaptiveReadahead(ses, block, 0)
	ses.readahead = readahead
	ses.lastReadOff = block.off
	ses.lastReadLen = block.len
	if block.end() > prevLastOffset {
		ses.lastOffset = block.end()
	}
	return readahead
}

func TestAdaptivePrefetchStartupProbeStaysConservative(t *testing.T) {
	f := newAdaptiveTestReader()
	ses := &session{}
	readSize := uint64(256 << 10)

	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, ses, 0, readSize))
	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, ses, 256<<20, readSize))
	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, ses, 0, readSize))
	require.EqualValues(t, 0, ses.sequentialReads)
}

func TestAdaptivePrefetchSequentialReadsRampQuickly(t *testing.T) {
	f := newAdaptiveTestReader()
	ses := &session{}
	readSize := uint64(512 << 10)
	offsets := []uint64{
		0,
		readSize,
		readSize * 2,
		readSize * 3,
		readSize * 4,
		readSize * 5,
	}
	expectedBlocks := []uint64{1, 1, 2, 4, 8, 12}

	for i, off := range offsets {
		readahead := applyAdaptiveRead(f, ses, off, readSize)
		require.Equalf(t, expectedBlocks[i]*f.r.blockSize, readahead, "read %d", i)
	}
}

func TestAdaptivePrefetchSeekDemotesDepth(t *testing.T) {
	f := newAdaptiveTestReader()
	ses := &session{}
	readSize := uint64(512 << 10)

	for i := 0; i < 6; i++ {
		applyAdaptiveRead(f, ses, uint64(i)*readSize, readSize)
	}
	require.Equal(t, uint64(12)*f.r.blockSize, ses.readahead)

	readahead := applyAdaptiveRead(f, ses, 64<<20, readSize)
	require.Equal(t, f.r.blockSize, readahead)
	require.EqualValues(t, 0, ses.sequentialReads)
}

func TestAdaptivePrefetchSessionsStayIndependent(t *testing.T) {
	f := newAdaptiveTestReader()
	streaming := &session{}
	probe := &session{}
	readSize := uint64(512 << 10)

	for i := 0; i < 6; i++ {
		applyAdaptiveRead(f, streaming, uint64(i)*readSize, readSize)
	}
	require.Equal(t, uint64(12)*f.r.blockSize, streaming.readahead)

	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, probe, 0, readSize))
	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, probe, 128<<20, readSize))
	require.Equal(t, f.r.blockSize, applyAdaptiveRead(f, probe, 0, readSize))

	require.Equal(t, uint64(12)*f.r.blockSize, streaming.readahead)
	require.Equal(t, f.r.blockSize, probe.readahead)
}
