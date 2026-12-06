package connectors

// Just enough protobuf to read and write TikTok's chat frames, so ez-chat.exe
// keeps its zero-dependency build. Fields we don't know are skipped.

import (
	"encoding/binary"
	"errors"
)

var errProto = errors.New("malformed protobuf")

// pbFields maps field number -> raw values in order (varints as uint64,
// length-delimited as []byte). Fixed32/64 are kept as their raw bytes.
type pbFields map[int][]any

func pbParse(b []byte) (pbFields, error) {
	f := pbFields{}
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errProto
		}
		b = b[n:]
		num, wt := int(key>>3), key&7
		switch wt {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return nil, errProto
			}
			f[num] = append(f[num], v)
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errProto
			}
			f[num] = append(f[num], b[:8])
			b = b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return nil, errProto
			}
			f[num] = append(f[num], b[n:n+int(l)])
			b = b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return nil, errProto
			}
			f[num] = append(f[num], b[:4])
			b = b[4:]
		default:
			return nil, errProto
		}
	}
	return f, nil
}

func (f pbFields) bytes(num int) []byte {
	if vs := f[num]; len(vs) > 0 {
		if b, ok := vs[0].([]byte); ok {
			return b
		}
	}
	return nil
}

func (f pbFields) str(num int) string { return string(f.bytes(num)) }

func (f pbFields) uint(num int) uint64 {
	if vs := f[num]; len(vs) > 0 {
		if v, ok := vs[0].(uint64); ok {
			return v
		}
	}
	return 0
}

func (f pbFields) bool(num int) bool { return f.uint(num) != 0 }

// msg parses an embedded message; a missing or bad one gives an empty set.
func (f pbFields) msg(num int) pbFields {
	m, err := pbParse(f.bytes(num))
	if err != nil {
		return pbFields{}
	}
	return m
}

// all returns every value of a repeated length-delimited field.
func (f pbFields) all(num int) [][]byte {
	var out [][]byte
	for _, v := range f[num] {
		if b, ok := v.([]byte); ok {
			out = append(out, b)
		}
	}
	return out
}

// pbWriter builds a message field by field.
type pbWriter struct{ b []byte }

func (w *pbWriter) key(num int, wt uint64) { w.b = binary.AppendUvarint(w.b, uint64(num)<<3|wt) }

func (w *pbWriter) uint(num int, v uint64) *pbWriter {
	if v != 0 {
		w.key(num, 0)
		w.b = binary.AppendUvarint(w.b, v)
	}
	return w
}

func (w *pbWriter) bytes(num int, v []byte) *pbWriter {
	if len(v) != 0 {
		w.key(num, 2)
		w.b = binary.AppendUvarint(w.b, uint64(len(v)))
		w.b = append(w.b, v...)
	}
	return w
}

func (w *pbWriter) str(num int, v string) *pbWriter { return w.bytes(num, []byte(v)) }
