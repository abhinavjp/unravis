package dotnetdiag

// A reader of the NetTrace (EventPipe) stream that keeps one thing: the fixed
// numeric runtime counters. Format: microsoft/perfview,
// src/TraceEvent/EventPipe/NetTraceFormat (version 4 and 5 streams). Bytes from
// the runtime are untrusted: every length is bounded before it is used, no
// text from the stream is kept or returned, and an event that does not decode
// is skipped.

import (
	"encoding/binary"
	"io"
	"math"
	"unicode/utf16"
)

const (
	tagNull  = 1
	tagBegin = 5
	tagEnd   = 6

	maxBlock      = 1 << 20 // the session asks for a 1 MB buffer, so no block is larger
	maxMetadata   = 256     // event kinds remembered per session
	maxFields     = 64      // fields of one event kind, counted across all nesting
	maxMetaRecord = 16 << 10
	maxDepth      = 3
	maxTextUnits  = 256
)

// The type codes of metadata fields (System.TypeCode).
const (
	tcObject   = 1
	tcBoolean  = 3
	tcChar     = 4
	tcSByte    = 5
	tcByte     = 6
	tcInt16    = 7
	tcUInt16   = 8
	tcInt32    = 9
	tcUInt32   = 10
	tcInt64    = 11
	tcUInt64   = 12
	tcSingle   = 13
	tcDouble   = 14
	tcDecimal  = 15
	tcDateTime = 16
	tcGUID     = 17
	tcString   = 18
)

type field struct {
	name string
	code int32
	sub  []field // only for tcObject
}

type eventKind struct {
	provider string
	fields   []field
}

// cursor reads bounded values out of one block. After the first short read it
// stays failed and returns zeros.
type cursor struct {
	b   []byte
	bad bool
}

func (c *cursor) take(n int) []byte {
	if c.bad || n < 0 || n > len(c.b) {
		c.bad = true
		return nil
	}
	v := c.b[:n]
	c.b = c.b[n:]
	return v
}

func (c *cursor) u8() byte {
	if v := c.take(1); v != nil {
		return v[0]
	}
	return 0
}

func (c *cursor) u16() uint16 {
	if v := c.take(2); v != nil {
		return binary.LittleEndian.Uint16(v)
	}
	return 0
}

func (c *cursor) u32() uint32 {
	if v := c.take(4); v != nil {
		return binary.LittleEndian.Uint32(v)
	}
	return 0
}

func (c *cursor) u64() uint64 {
	if v := c.take(8); v != nil {
		return binary.LittleEndian.Uint64(v)
	}
	return 0
}

func (c *cursor) uvarint() uint64 {
	var v uint64
	for shift := 0; shift < 64; shift += 7 {
		b := c.u8()
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v
		}
	}
	c.bad = true
	return 0
}

// text reads a null-terminated UTF-16 string. A longer one than any name the
// reader looks for is cut, and the rest is consumed.
func (c *cursor) text() string {
	var u []uint16
	for {
		r := c.u16()
		if r == 0 || c.bad {
			return string(utf16.Decode(u))
		}
		if len(u) < maxTextUnits {
			u = append(u, r)
		}
	}
}

// readFields reads a field list. left is how many more fields the whole record may hold, so nesting cannot multiply them.
func readFields(c *cursor, depth int, left *int) []field {
	n := int(int32(c.u32())) //nolint:gosec // a count checked on the next line
	if depth > maxDepth || n < 0 || n > *left {
		c.bad = true
		return nil
	}
	*left -= n
	out := make([]field, 0, n)
	for range n {
		f := field{code: int32(c.u32())} //nolint:gosec // a type code compared with constants
		if f.code == tcObject {
			f.sub = readFields(c, depth+1, left)
		}
		f.name = c.text()
		if c.bad {
			return nil
		}
		out = append(out, f)
	}
	return out
}

// values are the fields of one decoded counter payload that the reader uses.
type values struct {
	name                  string
	mean, increment, secs float64
	hasMean, hasIncrement bool
}

// decodePayload walks the payload by its metadata. It reports false when a
// field type is not one it can size.
func decodePayload(c *cursor, fields []field, v *values) bool {
	for _, f := range fields {
		switch f.code {
		case tcObject:
			if !decodePayload(c, f.sub, v) {
				return false
			}
		case tcString:
			s := c.text()
			if f.name == "Name" {
				v.name = s
			}
		case tcDouble, tcSingle:
			var x float64
			if f.code == tcDouble {
				x = math.Float64frombits(c.u64())
			} else {
				x = float64(math.Float32frombits(c.u32()))
			}
			switch f.name {
			case "Mean":
				v.mean, v.hasMean = x, true
			case "Increment":
				v.increment, v.hasIncrement = x, true
			case "IntervalSec":
				v.secs = x
			}
		case tcSByte, tcByte:
			c.take(1)
		case tcChar, tcInt16, tcUInt16:
			c.take(2)
		case tcInt32, tcUInt32:
			c.take(4)
		case tcInt64, tcUInt64, tcDateTime:
			c.take(8)
		case tcDecimal, tcGUID:
			c.take(16)
		default:
			return false // a boolean's size differs between writers; no counter has one
		}
		if c.bad {
			return false
		}
	}
	return true
}

// streamReader reads the object stream that follows the preamble.
type streamReader struct {
	r     io.Reader
	pos   int64 // bytes read from the start of the stream, for alignment
	kinds map[int32]eventKind
	buf   []byte
	// emit receives one counter payload of a known provider.
	emit func(provider string, v values)
}

func newStreamReader(r io.Reader, emit func(string, values)) *streamReader {
	return &streamReader{r: r, kinds: map[int32]eventKind{}, emit: emit}
}

func (s *streamReader) read(n int) ([]byte, error) {
	if n < 0 || n > maxBlock {
		return nil, newErr(ReasonBadStream, 0)
	}
	if cap(s.buf) < n {
		s.buf = make([]byte, n)
	}
	b := s.buf[:n]
	m, err := io.ReadFull(s.r, b)
	s.pos += int64(m)
	return b, err
}

func (s *streamReader) byteTag() (byte, error) {
	b, err := s.read(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// preamble reads and checks the fixed start of the stream.
func (s *streamReader) preamble() (Preamble, error) {
	b, err := s.read(PreambleLen)
	if err != nil {
		return Preamble{}, err
	}
	return ParsePreamble(b)
}

// object reads the next object. done is true at the end of the stream.
func (s *streamReader) object() (done bool, err error) {
	tag, err := s.byteTag()
	if err != nil {
		return false, err
	}
	if tag == tagNull {
		return true, nil
	}
	bad := newErr(ReasonBadStream, uint32(tag))
	if tag != tagBegin {
		return false, bad
	}
	// The type object: begin, null type, version, minimum reader version, name.
	head, err := s.read(14)
	if err != nil {
		return false, err
	}
	if head[0] != tagBegin || head[1] != tagNull {
		return false, bad
	}
	nameLen := int(binary.LittleEndian.Uint32(head[10:14]))
	if nameLen <= 0 || nameLen > 32 {
		return false, bad
	}
	nb, err := s.read(nameLen)
	if err != nil {
		return false, err
	}
	name := string(nb)
	if end, err := s.byteTag(); err != nil || end != tagEnd {
		return false, orBad(err, bad)
	}
	switch name {
	case "EventBlock", "MetadataBlock", "StackBlock", "SPBlock":
	default:
		return false, bad // an object this reader cannot size
	}
	sz, err := s.read(4)
	if err != nil {
		return false, err
	}
	size := int(int32(binary.LittleEndian.Uint32(sz))) //nolint:gosec // bounded by read
	if pad := int((4 - s.pos%4) % 4); pad > 0 {
		if _, err := s.read(pad); err != nil {
			return false, err
		}
	}
	body, err := s.read(size)
	if err != nil {
		return false, orBad(err, bad)
	}
	switch name {
	case "MetadataBlock":
		s.block(body, s.metadata)
	case "EventBlock":
		s.block(body, s.event)
	}
	if end, err := s.byteTag(); err != nil || end != tagEnd {
		return false, orBad(err, bad)
	}
	return false, nil
}

func orBad(err, bad error) error {
	if err != nil {
		return err
	}
	return bad
}

// block walks the event blobs of an event or metadata block. A block that does
// not decode is left at the failing blob.
func (s *streamReader) block(body []byte, each func(id int32, payload []byte)) {
	c := &cursor{b: body}
	size := int(c.u16())
	flags := c.u16()
	c.take(size - 4) // timestamps and reserved space
	compressed := flags&1 != 0
	var id int32
	var payloadSize int
	consumed := len(body) - len(c.b)
	for !c.bad && len(c.b) > 0 {
		if compressed {
			f := c.u8()
			if f&1 != 0 {
				id = int32(c.uvarint()) //nolint:gosec // an identifier, only used as a map key
			}
			if f&2 != 0 {
				c.uvarint() // sequence number
				c.uvarint() // capture thread
				c.uvarint() // processor
			}
			if f&4 != 0 {
				c.uvarint() // thread
			}
			if f&8 != 0 {
				c.uvarint() // stack
			}
			c.uvarint() // timestamp delta
			if f&16 != 0 {
				c.take(16)
			}
			if f&32 != 0 {
				c.take(16)
			}
			if f&128 != 0 {
				n := c.uvarint()
				if n > maxBlock {
					return
				}
				payloadSize = int(n)
			}
		} else {
			c.u32() // event size
			id = int32(c.u32() & 0x7fffffff)
			c.take(4 + 8 + 8 + 4 + 4 + 8 + 16 + 16)
			n := c.u32()
			if n > maxBlock {
				return
			}
			payloadSize = int(n)
		}
		p := c.take(payloadSize)
		if c.bad {
			return
		}
		each(id, p)
		if !compressed { // uncompressed blobs start on a 4-byte boundary
			c.take((4 - (len(body)-len(c.b)-consumed)%4) % 4)
		}
	}
}

func (s *streamReader) metadata(_ int32, p []byte) {
	if len(p) > maxMetaRecord {
		return
	}
	c := &cursor{b: p}
	id := int32(c.u32()) //nolint:gosec // an identifier, only used as a map key
	provider := c.text()
	c.u32() // event id
	event := c.text()
	c.take(8 + 4 + 4) // keywords, version, level
	if c.bad || event != "EventCounters" || !knownProvider(provider) {
		return
	}
	left := maxFields
	fields := readFields(c, 0, &left)
	if c.bad || (len(s.kinds) >= maxMetadata) {
		return
	}
	s.kinds[id] = eventKind{provider: provider, fields: fields}
}

func (s *streamReader) event(id int32, p []byte) {
	k, ok := s.kinds[id]
	if !ok {
		return
	}
	var v values
	if decodePayload(&cursor{b: p}, k.fields, &v) {
		s.emit(k.provider, v)
	}
}
