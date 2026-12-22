package blackbox

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/json"
	"io"
	"time"
)

// PackedSamples is a read whose samples are held as compressed lines, one block
// per hourly file, and decoded a file at a time (BL-AUD-075): a week of decoded
// samples was most of the chart's heap.
type PackedSamples struct {
	parts []packedPart // newest file first
}

type packedPart struct {
	data  []byte
	first time.Time // the earliest sample of the file
}

// ReadPacked is ReadSamples with the samples left packed. The report's Samples
// stays 0: it is the number of samples Each hands out.
func ReadPacked(ctx context.Context, src Source, m Manifest, from, to time.Time) (*PackedSamples, ReadReport, error) {
	p := &PackedSamples{}
	var buf bytes.Buffer
	zw, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		return nil, ReadReport{}, err
	}
	var first time.Time
	n := 0
	rep, _, err := readWindow(ctx, src, m, from, to, ReadOptions{},
		func(s Sample, line []byte) {
			if n == 0 || s.T.Before(first) {
				first = s.T
			}
			n++
			// Writes to a buffer do not fail.
			_, _ = zw.Write(line)
			_, _ = zw.Write([]byte{'\n'})
		},
		func(keep bool) {
			_ = zw.Close()
			if keep && n > 0 {
				p.parts = append(p.parts, packedPart{data: bytes.Clone(buf.Bytes()), first: first})
			}
			buf.Reset()
			zw.Reset(&buf)
			n = 0
		})
	return p, rep, err
}

// Each hands out the samples in the order and with the duplicates dropped as
// ReadSamples returns them, until yield answers false.
func (p *PackedSamples) Each(yield func(*Sample) bool) {
	// floor[i] is the earliest sample of parts[0..i]: nothing still to be decoded
	// is older, so anything before it can be handed out.
	floor := make([]time.Time, len(p.parts))
	for i, part := range p.parts {
		floor[i] = part.first
		if i > 0 && floor[i-1].Before(part.first) {
			floor[i] = floor[i-1]
		}
	}
	var pending []Sample
	for i := len(p.parts) - 1; i >= 0; i-- {
		pending = mergeSamples(pending, unpack(p.parts[i].data))
		done := 0
		for done < len(pending) && (i == 0 || pending[done].T.Before(floor[i-1])) {
			if !yield(&pending[done]) {
				return
			}
			done++
		}
		pending = append([]Sample(nil), pending[done:]...)
	}
}

// unpack decodes one file's lines; each was decoded once already.
func unpack(data []byte) []Sample {
	zr := flate.NewReader(bytes.NewReader(data))
	defer func() { _ = zr.Close() }()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil
	}
	var out []Sample
	for line := range bytes.SplitSeq(raw, []byte{'\n'}) {
		var s Sample
		if len(line) == 0 || json.Unmarshal(line, &s) != nil {
			continue
		}
		s.T = s.T.UTC()
		out = append(out, s)
	}
	return out
}
