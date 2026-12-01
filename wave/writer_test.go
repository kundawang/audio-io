package wave

import (
	ioBytes "bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jonchammer/audio-io/bytes"
)

// ------------------------------------------------------------------------- //
// NewWriter
// ------------------------------------------------------------------------- //

func TestNewWriter_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	// Verify that 'w' was initialized correctly
	require.Equal(t, baseWriter, w.baseWriter)
	require.Equal(t, SampleTypeUint8, w.sampleType)
	require.Equal(t, uint32(44100), w.formatChunkData.FrameRate)
	require.Equal(t, uint16(1), w.formatChunkData.ChannelCount)
	require.Nil(t, w.factChunkData)
	require.Equal(t, uint32(0), w.dataBytes)
}

func TestNewWriter_WithFactChunk(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	// Verify that 'w' was initialized correctly
	require.Equal(t, baseWriter, w.baseWriter)
	require.Equal(t, SampleTypeFloat32, w.sampleType)
	require.Equal(t, uint32(44100), w.formatChunkData.FrameRate)
	require.Equal(t, uint16(1), w.formatChunkData.ChannelCount)
	require.NotNil(t, w.factChunkData)
	require.Equal(t, uint32(0), w.factChunkData.SampleFrames)
	require.Equal(t, uint32(0), w.dataBytes)
}

func TestNewWriter_Errors(t *testing.T) {

	baseWriter := &bytes.Writer{}

	// Invalid option (e.g. bad sample type)
	_, err := NewWriter(
		baseWriter, SampleType(-1), 44100,
	)
	require.ErrorIs(t, err, ErrWriterInvalidSampleType)
}

// ------------------------------------------------------------------------- //
// Flush
// ------------------------------------------------------------------------- //

func TestWriter_Flush_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteFloat32([]float32{0.0, 1.0, 0.0, -1.0})
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_Flush_NoData(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_Flush_WithPadding(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0, 1, 2})
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_Flush_InvalidByteCount(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
		WithChannelCount(2),
	)
	require.NoError(t, err)

	// 3 bytes with 2 channels is invalid
	err = w.WriteUint8([]byte{0, 1, 2})
	require.NoError(t, err)

	err = w.Flush()
	require.ErrorIs(t, err, ErrWriterInvalidByteCount)
}

// TestWriter_Flush_Repeated verifies that calling Flush multiple times without
// writing any new samples leaves the file byte-for-byte unchanged, and that the
// single padding byte added after an odd number of samples is not duplicated.
func TestWriter_Flush_Repeated(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0xAB})
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)
	first := append([]byte(nil), baseWriter.Bytes()...)

	// 44 byte preamble + 1 sample byte + 1 padding byte
	require.Equal(t, 46, len(first))
	require.Equal(t, uint32(1), binary.LittleEndian.Uint32(first[40:44]))
	require.Equal(t, []byte{0xAB}, first[44:45])
	require.Equal(t, byte(0x00), first[45])

	// Flushing again must not overwrite the sample with padding, nor add a
	// second padding byte.
	err = w.Flush()
	require.NoError(t, err)
	require.Equal(t, first, baseWriter.Bytes())

	err = w.Flush()
	require.NoError(t, err)
	require.Equal(t, first, baseWriter.Bytes())
}

// TestWriter_Flush_RepeatedThenAppend verifies the scenario described in the
// bug report: an 8-bit sample 0xAB is flushed twice, then 0xCD is appended. The
// new sample must be placed directly after the existing sample (replacing the
// padding byte), and the padding byte must only appear at the very end of the
// final data.
func TestWriter_Flush_RepeatedThenAppend(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0xAB})
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0xCD})
	require.NoError(t, err)

	err = w.Flush()
	require.NoError(t, err)

	data := baseWriter.Bytes()

	// 44 byte preamble + 2 sample bytes. The data chunk has an even size, so
	// no padding byte is present.
	require.Equal(t, 46, len(data))

	// Check RIFF chunk
	require.Equal(t, []byte("RIFF"), data[:4])
	require.Equal(t, uint32(38), binary.LittleEndian.Uint32(data[4:8]))
	require.Equal(t, []byte("WAVE"), data[8:12])

	// Check fmt chunk
	require.Equal(t, []byte("fmt "), data[12:16])
	require.Equal(t, uint32(16), binary.LittleEndian.Uint32(data[16:20]))
	require.Equal(t, uint16(0x01), binary.LittleEndian.Uint16(data[20:22]))
	require.Equal(t, uint16(1), binary.LittleEndian.Uint16(data[22:24]))
	require.Equal(t, uint32(44100), binary.LittleEndian.Uint32(data[24:28]))
	require.Equal(t, uint32(44100), binary.LittleEndian.Uint32(data[28:32]))
	require.Equal(t, uint16(1), binary.LittleEndian.Uint16(data[32:34]))
	require.Equal(t, uint16(8), binary.LittleEndian.Uint16(data[34:36]))

	// Check data chunk. The padding byte from the first flush must NOT appear
	// between the two samples.
	require.Equal(t, []byte("data"), data[36:40])
	require.Equal(t, uint32(2), binary.LittleEndian.Uint32(data[40:44]))
	require.Equal(t, []byte{0xAB, 0xCD}, data[44:46])

	// Verify the reader sees the same data.
	r := NewReader(ioBytes.NewReader(data))
	header, err := r.Header()
	require.NoError(t, err)
	require.Equal(t, uint32(46), header.ReportedFileSizeBytes)
	require.Equal(t, uint32(2), header.DataBytes)
	require.Equal(t, uint32(2), header.FrameCount())

	buffer := make([]uint8, header.SampleCount())
	n, err := r.ReadUint8(buffer)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, []byte{0xAB, 0xCD}, buffer[:n])

	// A final repeated flush must remain stable.
	snapshot := append([]byte(nil), data...)
	err = w.Flush()
	require.NoError(t, err)
	require.Equal(t, snapshot, baseWriter.Bytes())
}

// TestWriter_Flush_RepeatedThenAppend_Odd verifies that appending an odd
// number of samples after a flush results in exactly one padding byte at the
// very end of the data, with the data chunk size still excluding it.
func TestWriter_Flush_RepeatedThenAppend_Odd(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0xAB})
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)
	require.Equal(t, 46, baseWriter.Len())

	// Add two more samples: total 3 bytes, which is odd.
	err = w.WriteUint8([]byte{0xCD, 0xEF})
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)

	data := baseWriter.Bytes()

	// 44 byte preamble + 3 samples + 1 padding byte
	require.Equal(t, 48, len(data))
	require.Equal(t, uint32(3), binary.LittleEndian.Uint32(data[40:44]))
	require.Equal(t, []byte{0xAB, 0xCD, 0xEF}, data[44:47])
	require.Equal(t, byte(0x00), data[47])

	r := NewReader(ioBytes.NewReader(data))
	header, err := r.Header()
	require.NoError(t, err)
	require.Equal(t, uint32(3), header.DataBytes)

	buffer := make([]uint8, header.SampleCount())
	n, err := r.ReadUint8(buffer)
	require.NoError(t, err)
	require.Equal(t, []byte{0xAB, 0xCD, 0xEF}, buffer[:n])
}

// TestWriter_Flush_RepeatedThenAppend_Multichannel verifies that resuming a
// multi-byte, multi-channel writer after a flush keeps frames contiguous.
func TestWriter_Flush_RepeatedThenAppend_Multichannel(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeInt16, 44100, WithChannelCount(2),
	)
	require.NoError(t, err)

	err = w.WriteInt16([]int16{1, -1})
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)

	err = w.WriteInt16([]int16{2, -2})
	require.NoError(t, err)
	err = w.Flush()
	require.NoError(t, err)

	data := baseWriter.Bytes()
	require.Equal(t, 52, len(data))
	require.Equal(t, uint32(8), binary.LittleEndian.Uint32(data[40:44]))

	readData := make([]int16, 4)
	err = binary.Read(ioBytes.NewReader(data[44:52]), binary.LittleEndian, readData)
	require.NoError(t, err)
	require.Equal(t, []int16{1, -1, 2, -2}, readData)

	r := NewReader(ioBytes.NewReader(data))
	header, err := r.Header()
	require.NoError(t, err)
	buffer := make([]int16, header.SampleCount())
	n, err := r.ReadInt16(buffer)
	require.NoError(t, err)
	require.Equal(t, []int16{1, -1, 2, -2}, buffer[:n])
}

// ------------------------------------------------------------------------- //
// WriteUint8
// ------------------------------------------------------------------------- //

func TestWriter_WriteUint8_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0, 1, 2, 3})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteUint8_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0, 1, 2, 3})
	require.ErrorIs(t, err, ErrWriterExpectedUint8)
}

// ------------------------------------------------------------------------- //
// WriteInt16
// ------------------------------------------------------------------------- //

func TestWriter_WriteInt16_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeInt16, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt16([]int16{0, 32737, 0, -32768})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteInt16_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt16([]int16{0, 32737, 0, -32768})
	require.ErrorIs(t, err, ErrWriterExpectedInt16)
}

// ------------------------------------------------------------------------- //
// WriteInt24
// ------------------------------------------------------------------------- //

func TestWriter_WriteInt24_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeInt24, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt24([]int32{0, 8388607, 0, -8388608})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteInt24_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt24([]int32{0, 8388607, 0, -8388608})
	require.ErrorIs(t, err, ErrWriterExpectedInt24)
}

// ------------------------------------------------------------------------- //
// WriteInt32
// ------------------------------------------------------------------------- //

func TestWriter_WriteInt32_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeInt32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt32([]int32{0, 2147483647, 0, -2147483648})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteInt32_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteInt32([]int32{0, 2147483647, 0, -2147483648})
	require.ErrorIs(t, err, ErrWriterExpectedInt32)
}

// ------------------------------------------------------------------------- //
// WriteFloat32
// ------------------------------------------------------------------------- //

func TestWriter_WriteFloat32_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat32, 44100,
	)
	require.NoError(t, err)

	err = w.WriteFloat32([]float32{0.0, 1.0, 0.0, -1.0})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteFloat32_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteFloat32([]float32{0.0, 1.0, 0.0, -1.0})
	require.ErrorIs(t, err, ErrWriterExpectedFloat32)
}

// ------------------------------------------------------------------------- //
// WriteFloat64
// ------------------------------------------------------------------------- //

func TestWriter_WriteFloat64_Normal(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeFloat64, 44100,
	)
	require.NoError(t, err)

	err = w.WriteFloat64([]float64{0.0, 1.0, 0.0, -1.0})
	require.NoError(t, err)
	require.Greater(t, baseWriter.Len(), 0)
}

func TestWriter_WriteFloat64_InvalidSampleType(t *testing.T) {
	baseWriter := &bytes.Writer{}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteFloat64([]float64{0.0, 1.0, 0.0, -1.0})
	require.ErrorIs(t, err, ErrWriterExpectedFloat64)
}

// ------------------------------------------------------------------------- //
// Failure handling
// ------------------------------------------------------------------------- //

// failAfterWriter wraps a bytes.Writer and fails every write once a threshold
// has been reached. It is used to simulate I/O errors mid-stream.
type failAfterWriter struct {
	inner     bytes.Writer
	remaining int
	err       error
}

func (f *failAfterWriter) Write(p []byte) (int, error) {
	if f.remaining < len(p) {
		n, _ := f.inner.Write(p[:f.remaining])
		f.remaining = 0
		return n, f.err
	}
	f.remaining -= len(p)
	return f.inner.Write(p)
}

func (f *failAfterWriter) Seek(offset int64, whence int) (int64, error) {
	return f.inner.Seek(offset, whence)
}

// TestWriter_WriteFailure_FlushReportsError verifies that a failed audio write
// is not followed by a successful Flush that would report a complete file.
func TestWriter_WriteFailure_FlushReportsError(t *testing.T) {
	writeErr := errors.New("disk full")
	baseWriter := &failAfterWriter{
		remaining: 44, // allow the preamble, fail on the audio data
		err:       writeErr,
	}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	err = w.WriteUint8([]byte{0xAB})
	require.ErrorIs(t, err, writeErr)

	// Flush must not claim success (and thus must not rewrite a header that
	// would make the truncated file look complete).
	err = w.Flush()
	require.ErrorIs(t, err, writeErr)

	// Subsequent writes also fail with the original error.
	err = w.WriteUint8([]byte{0xCD})
	require.ErrorIs(t, err, writeErr)
}

// TestWriter_FlushFailure_ReportsError verifies that a failed Flush is sticky
// and that repeated flushes don't report success.
func TestWriter_FlushFailure_ReportsError(t *testing.T) {
	writeErr := errors.New("disk full")
	baseWriter := &failAfterWriter{
		remaining: 45, // allow the preamble plus the sample, fail on padding
		err:       writeErr,
	}
	w, err := NewWriter(
		baseWriter, SampleTypeUint8, 44100,
	)
	require.NoError(t, err)

	// An odd number of samples forces a padding write, which will fail.
	err = w.WriteUint8([]byte{0xAB})
	require.NoError(t, err)

	err = w.Flush()
	require.ErrorIs(t, err, writeErr)

	err = w.Flush()
	require.ErrorIs(t, err, writeErr)
}
