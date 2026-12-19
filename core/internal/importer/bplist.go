package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

// A small reader for Apple's binary property lists ("bplist00"), the format of
// Notability's Session.plist. It turns the file into plain Go values: nil,
// bool, int64, float64, string, []byte, uid, []any and map[string]any.
// Dates come back as float64 seconds since 2001, which is all an import needs.

// uid is a reference into an NSKeyedArchiver's $objects.
type uid uint64

var errPlist = errors.New("not a binary property list Styli can read")

type bplist struct {
	b       []byte
	refSize int
	offsets []uint64
	depth   int
	visits  int
}

// parseBplist reads a whole binary property list.
func parseBplist(b []byte) (any, error) {
	if len(b) < 40 || !bytes.HasPrefix(b, []byte("bplist00")) {
		return nil, errPlist
	}
	t := b[len(b)-32:]
	offSize := int(t[6])
	refSize := int(t[7])
	n := binary.BigEndian.Uint64(t[8:16])
	top := binary.BigEndian.Uint64(t[16:24])
	table := binary.BigEndian.Uint64(t[24:32])
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 || n == 0 || top >= n {
		return nil, errPlist
	}
	end := uint64(len(b) - 32)
	if table > end || n > (end-table)/uint64(offSize) {
		return nil, errPlist
	}
	p := &bplist{b: b, refSize: refSize, offsets: make([]uint64, n)}
	for i := range p.offsets {
		p.offsets[i] = readUint(b[table+uint64(i*offSize):], offSize)
		if p.offsets[i] >= table {
			return nil, errPlist
		}
	}
	return p.object(top)
}

func readUint(b []byte, size int) uint64 {
	var v uint64
	for i := 0; i < size; i++ {
		v = v<<8 | uint64(b[i])
	}
	return v
}

// object reads object number i. Containers nest by reference; a list that
// refers back into itself is refused by the depth limit.
func (p *bplist) object(i uint64) (any, error) {
	if i >= uint64(len(p.offsets)) {
		return nil, errPlist
	}
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 64 {
		return nil, fmt.Errorf("%w: nested too deeply", errPlist)
	}
	// Containers are expanded each time they are referred to, so a list that
	// names the same list twice, 40 levels down, would mean 2^40 reads. Each
	// real reference takes at least a byte of the file, so a plist never needs
	// more reads than it has bytes.
	if p.visits++; p.visits > len(p.b) {
		return nil, fmt.Errorf("%w: too many shared parts", errPlist)
	}
	o := p.offsets[i]
	b := p.b
	m := b[o]
	kind, low := m>>4, int(m&0x0f)
	o++
	// count reads the length of a string, data or container: in the low four
	// bits, or after them as an integer when they are all set.
	count := func() (int, error) {
		if low != 0x0f {
			return low, nil
		}
		if o >= uint64(len(b)) || b[o]>>4 != 1 {
			return 0, errPlist
		}
		size := 1 << (b[o] & 0x0f)
		o++
		if size > 8 || o+uint64(size) > uint64(len(b)) {
			return 0, errPlist
		}
		v := readUint(b[o:], size)
		o += uint64(size)
		if v > uint64(len(b)) {
			return 0, errPlist
		}
		return int(v), nil
	}
	need := func(n uint64) error {
		if o+n > uint64(len(b)) {
			return errPlist
		}
		return nil
	}
	switch kind {
	case 0x0:
		switch m {
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		}
		return nil, nil
	case 0x1:
		size := uint64(1) << low
		if size > 16 || need(size) != nil {
			return nil, errPlist
		}
		if size == 16 { // a 128-bit integer: the low 8 bytes are the value
			return int64(binary.BigEndian.Uint64(b[o+8:])), nil
		}
		v := readUint(b[o:], int(size))
		if size == 8 {
			return int64(v), nil
		}
		return int64(v), nil // 1, 2 and 4 byte integers are unsigned
	case 0x2:
		switch low {
		case 2:
			if need(4) != nil {
				return nil, errPlist
			}
			return float64(math.Float32frombits(binary.BigEndian.Uint32(b[o:]))), nil
		case 3:
			if need(8) != nil {
				return nil, errPlist
			}
			return math.Float64frombits(binary.BigEndian.Uint64(b[o:])), nil
		}
		return nil, errPlist
	case 0x3:
		if need(8) != nil {
			return nil, errPlist
		}
		return math.Float64frombits(binary.BigEndian.Uint64(b[o:])), nil
	case 0x4:
		n, err := count()
		if err != nil || need(uint64(n)) != nil {
			return nil, errPlist
		}
		return b[o : o+uint64(n) : o+uint64(n)], nil
	case 0x5:
		n, err := count()
		if err != nil || need(uint64(n)) != nil {
			return nil, errPlist
		}
		return string(b[o : o+uint64(n)]), nil
	case 0x6:
		n, err := count()
		if err != nil || need(uint64(n)*2) != nil {
			return nil, errPlist
		}
		u := make([]uint16, n)
		for k := range u {
			u[k] = binary.BigEndian.Uint16(b[o+uint64(2*k):])
		}
		return string(utf16.Decode(u)), nil
	case 0x8:
		size := low + 1
		if need(uint64(size)) != nil {
			return nil, errPlist
		}
		return uid(readUint(b[o:], size)), nil
	case 0xA, 0xC:
		n, err := count()
		if err != nil || need(uint64(n*p.refSize)) != nil {
			return nil, errPlist
		}
		out := make([]any, n)
		for k := range out {
			v, err := p.object(readUint(b[o+uint64(k*p.refSize):], p.refSize))
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case 0xD:
		n, err := count()
		if err != nil || need(uint64(2*n*p.refSize)) != nil {
			return nil, errPlist
		}
		out := make(map[string]any, n)
		for k := 0; k < n; k++ {
			key, err := p.object(readUint(b[o+uint64(k*p.refSize):], p.refSize))
			if err != nil {
				return nil, err
			}
			ks, ok := key.(string)
			if !ok {
				return nil, errPlist
			}
			v, err := p.object(readUint(b[o+uint64((n+k)*p.refSize):], p.refSize))
			if err != nil {
				return nil, err
			}
			out[ks] = v
		}
		return out, nil
	}
	return nil, errPlist
}

// archive is an NSKeyedArchiver plist: a flat list of objects that refer to
// each other by uid. Values are resolved as they are asked for, so a cycle in
// the file costs nothing until something walks it.
type archive struct {
	objects []any
	root    any
}

func newArchive(b []byte) (*archive, error) {
	v, err := parseBplist(b)
	if err != nil {
		return nil, err
	}
	top, _ := v.(map[string]any)
	objs, _ := top["$objects"].([]any)
	tops, _ := top["$top"].(map[string]any)
	if objs == nil || tops == nil {
		return nil, fmt.Errorf("%w: not a keyed archive", errPlist)
	}
	a := &archive{objects: objs}
	for _, k := range []string{"root", "$0"} {
		if r, ok := tops[k]; ok {
			a.root = a.get(r)
			return a, nil
		}
	}
	return nil, fmt.Errorf("%w: the archive has no root", errPlist)
}

// get follows a uid to its object (other values are returned as they are).
// The "$null" string reads as nil.
func (a *archive) get(v any) any {
	for i := 0; i < 8; i++ {
		u, ok := v.(uid)
		if !ok {
			break
		}
		if uint64(u) >= uint64(len(a.objects)) {
			return nil
		}
		v = a.objects[u]
	}
	if s, ok := v.(string); ok && s == "$null" {
		return nil
	}
	return v
}

// field is a key of an archived object, followed.
func (a *archive) field(obj any, key string) any {
	m, _ := a.get(obj).(map[string]any)
	if m == nil {
		return nil
	}
	if v, ok := m[key]; ok {
		return a.get(v)
	}
	if _, ok := m["NS.keys"]; ok { // an archived NSDictionary
		return a.dict(m)[key]
	}
	return nil
}

// path follows keys one after another.
func (a *archive) path(obj any, keys ...string) any {
	for _, k := range keys {
		obj = a.field(obj, k)
	}
	return obj
}

// list reads an archived NSArray, in either the newer form (NS.objects) or
// the older one (NS.object.0, NS.object.1, ...), or a plain array.
func (a *archive) list(obj any) []any {
	obj = a.get(obj)
	if arr, ok := obj.([]any); ok {
		out := make([]any, len(arr))
		for i, v := range arr {
			out[i] = a.get(v)
		}
		return out
	}
	m, _ := obj.(map[string]any)
	if m == nil {
		return nil
	}
	if arr, ok := m["NS.objects"].([]any); ok {
		out := make([]any, len(arr))
		for i, v := range arr {
			out[i] = a.get(v)
		}
		return out
	}
	var out []any
	for i := 0; ; i++ {
		v, ok := m[fmt.Sprintf("NS.object.%d", i)]
		if !ok {
			return out
		}
		out = append(out, a.get(v))
	}
}

// dict reads an archived NSDictionary (NS.keys with NS.objects, or the older
// NS.key.N with NS.object.N). An object that is neither is returned with its
// own keys followed.
func (a *archive) dict(obj any) map[string]any {
	m, _ := a.get(obj).(map[string]any)
	if m == nil {
		return nil
	}
	out := map[string]any{}
	if ks, ok := m["NS.keys"].([]any); ok {
		vs, _ := m["NS.objects"].([]any)
		for i, k := range ks {
			if s, ok := a.get(k).(string); ok && i < len(vs) {
				out[s] = a.get(vs[i])
			}
		}
		return out
	}
	if _, ok := m["NS.key.0"]; ok {
		for i := 0; ; i++ {
			k, ok := m[fmt.Sprintf("NS.key.%d", i)]
			if !ok {
				return out
			}
			if s, ok := a.get(k).(string); ok {
				out[s] = a.get(m[fmt.Sprintf("NS.object.%d", i)])
			}
		}
	}
	for k, v := range m {
		out[k] = a.get(v)
	}
	return out
}

// str reads a string, whether stored plainly or as an archived NSString.
func (a *archive) str(obj any) string {
	obj = a.get(obj)
	switch v := obj.(type) {
	case string:
		return v
	case map[string]any:
		if s, ok := a.get(v["NS.string"]).(string); ok {
			return s
		}
		if b, ok := a.get(v["NS.bytes"]).([]byte); ok {
			return string(b)
		}
	}
	return ""
}

// data reads bytes, whether stored plainly or as an archived NSData.
func (a *archive) data(obj any) []byte {
	obj = a.get(obj)
	switch v := obj.(type) {
	case []byte:
		return v
	case map[string]any:
		if b, ok := a.get(v["NS.data"]).([]byte); ok {
			return b
		}
	}
	return nil
}

// num reads a number as a float64 (ok is false if it is not one).
func num(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case bool:
		if n {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}
