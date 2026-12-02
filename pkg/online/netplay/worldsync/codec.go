package worldsync

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"

	"github.com/nsgo-dev/game/pkg/online/netplay"
	"github.com/nsgo-dev/game/pkg/online/netplay/wire"
)

// Wire frame constants for worldsync payloads stored in netplay.EntityState.Props.
const (
	frameMagic0 byte = 'W'
	frameMagic1 byte = 0x01

	frameHasSpawnData     byte = 1 << 0
	frameHasComponents    byte = 1 << 1
	frameHasClientSeq     byte = 1 << 2
	frameHasCorrectionSeq byte = 1 << 3
	frameFlagsValid       byte = frameHasSpawnData | frameHasComponents | frameHasClientSeq | frameHasCorrectionSeq

	compFlagRemoved     byte = 1 << 0
	compFlagBinary      byte = 1 << 1
	compFlagClientOwned byte = 1 << 2
	compFlagsValid      byte = compFlagRemoved | compFlagBinary | compFlagClientOwned

	maxFrameComponents = 4096
)

// ErrMalformedPayload reports a corrupt or incompatible worldsync payload inside EntityState.Props.
var ErrMalformedPayload = errors.New("worldsync: malformed replication payload")

type wireComponent struct {
	name        string
	removed     bool
	binary      bool
	clientOwned bool
	data        []byte
}

type wireFrame struct {
	tableHash        uint64
	hasSpawnData     bool
	spawnData        []byte
	hasClientSeq     bool
	clientSeq        uint32
	hasCorrectionSeq bool
	correctionSeq    uint32
	components       []wireComponent
}

func encodeWireFrame(f wireFrame) []byte {
	var flags byte
	if f.hasSpawnData {
		flags |= frameHasSpawnData
	}
	if len(f.components) > 0 {
		flags |= frameHasComponents
	}
	if f.hasClientSeq {
		flags |= frameHasClientSeq
	}
	if f.hasCorrectionSeq {
		flags |= frameHasCorrectionSeq
	}

	buf := make([]byte, 0, 16+len(f.spawnData)+len(f.components)*24)
	buf = append(buf, frameMagic0, frameMagic1)
	buf = binary.LittleEndian.AppendUint64(buf, f.tableHash)
	buf = append(buf, flags)

	if f.hasClientSeq {
		buf = binary.AppendUvarint(buf, uint64(f.clientSeq))
	}
	if f.hasCorrectionSeq {
		buf = binary.AppendUvarint(buf, uint64(f.correctionSeq))
	}
	if f.hasSpawnData {
		buf = binary.AppendUvarint(buf, uint64(len(f.spawnData)))
		buf = append(buf, f.spawnData...)
	}
	if len(f.components) > 0 {
		buf = binary.AppendUvarint(buf, uint64(len(f.components)))
		for _, c := range f.components {
			var cf byte
			if c.removed {
				cf |= compFlagRemoved
			}
			if c.binary {
				cf |= compFlagBinary
			}
			if c.clientOwned {
				cf |= compFlagClientOwned
			}
			buf = append(buf, cf)
			buf = binary.AppendUvarint(buf, uint64(len(c.name)))
			buf = append(buf, c.name...)
			if !c.removed {
				buf = binary.AppendUvarint(buf, uint64(len(c.data)))
				buf = append(buf, c.data...)
			}
		}
	}
	return buf
}

func decodeWireFrame(src []byte) (wireFrame, error) {
	if len(src) < 11 {
		return wireFrame{}, fmt.Errorf("%w: truncated header (%d bytes)", ErrMalformedPayload, len(src))
	}
	if src[0] != frameMagic0 || src[1] != frameMagic1 {
		return wireFrame{}, fmt.Errorf("%w: unexpected magic 0x%02x%02x", ErrMalformedPayload, src[0], src[1])
	}
	f := wireFrame{
		tableHash: binary.LittleEndian.Uint64(src[2:10]),
	}
	flags := src[10]
	if flags&^frameFlagsValid != 0 {
		return wireFrame{}, fmt.Errorf("%w: unknown frame flags 0x%02x", ErrMalformedPayload, flags)
	}
	src = src[11:]

	if flags&frameHasClientSeq != 0 {
		v, n := binary.Uvarint(src)
		if n <= 0 || v > math.MaxUint32 {
			return wireFrame{}, fmt.Errorf("%w: invalid client sequence", ErrMalformedPayload)
		}
		f.hasClientSeq = true
		f.clientSeq = uint32(v)
		src = src[n:]
	}
	if flags&frameHasCorrectionSeq != 0 {
		v, n := binary.Uvarint(src)
		if n <= 0 || v > math.MaxUint32 {
			return wireFrame{}, fmt.Errorf("%w: invalid correction sequence", ErrMalformedPayload)
		}
		f.hasCorrectionSeq = true
		f.correctionSeq = uint32(v)
		src = src[n:]
	}
	if flags&frameHasSpawnData != 0 {
		slen, n := binary.Uvarint(src)
		if n <= 0 || uint64(len(src)-n) < slen {
			return wireFrame{}, fmt.Errorf("%w: invalid spawn data length", ErrMalformedPayload)
		}
		src = src[n:]
		f.hasSpawnData = true
		if slen > 0 {
			f.spawnData = slices.Clone(src[:slen])
		}
		src = src[slen:]
	}
	if flags&frameHasComponents != 0 {
		count, n := binary.Uvarint(src)
		if n <= 0 || count > maxFrameComponents || count > uint64(len(src)-n) {
			return wireFrame{}, fmt.Errorf("%w: invalid component count %d", ErrMalformedPayload, count)
		}
		src = src[n:]
		f.components = make([]wireComponent, 0, count)
		seenNames := make(map[string]struct{}, count)
		for range count {
			if len(src) < 2 {
				return wireFrame{}, fmt.Errorf("%w: truncated component entry", ErrMalformedPayload)
			}
			cf := src[0]
			if cf&^compFlagsValid != 0 {
				return wireFrame{}, fmt.Errorf("%w: unknown component flags 0x%02x", ErrMalformedPayload, cf)
			}
			src = src[1:]
			nlen, m := binary.Uvarint(src)
			if m <= 0 || nlen == 0 || uint64(len(src)-m) < nlen {
				return wireFrame{}, fmt.Errorf("%w: invalid component name length", ErrMalformedPayload)
			}
			src = src[m:]
			name := string(src[:nlen])
			if _, dup := seenNames[name]; dup {
				return wireFrame{}, fmt.Errorf("%w: duplicate component %q", ErrMalformedPayload, name)
			}
			seenNames[name] = struct{}{}
			src = src[nlen:]
			wc := wireComponent{
				name:        name,
				removed:     cf&compFlagRemoved != 0,
				binary:      cf&compFlagBinary != 0,
				clientOwned: cf&compFlagClientOwned != 0,
			}
			if !wc.removed {
				dlen, k := binary.Uvarint(src)
				if k <= 0 || uint64(len(src)-k) < dlen {
					return wireFrame{}, fmt.Errorf("%w: invalid component %q data length", ErrMalformedPayload, name)
				}
				src = src[k:]
				if dlen > 0 {
					wc.data = slices.Clone(src[:dlen])
				}
				src = src[dlen:]
			}
			f.components = append(f.components, wc)
		}
	}
	if len(src) != 0 {
		return wireFrame{}, fmt.Errorf("%w: %d trailing bytes", ErrMalformedPayload, len(src))
	}
	return f, nil
}

// LayoutCodec encodes and decodes component values of type T into compact wire bytes,
// such as quantized #1442 layout codecs or custom binary codecs. When provided via WithCodec
// or derived from ReplicatorConfig.Layouts, it takes precedence over entities.RegisterCodec.
type LayoutCodec[T any] struct {
	Encode func(v T) ([]byte, error)
	Decode func(data []byte) (T, error)
}

func (c LayoutCodec[T]) valid() bool {
	return c.Encode != nil && c.Decode != nil
}

// layoutCodecFromField constructs a deterministic binary LayoutCodec[T] from a
// netplay.LayoutField when T's Go shape matches the field's declared wire type
// (such as quantized vec2/vec3/f32 or fixed integer types). Returns (zero, false)
// when T does not match the layout field shape so callers fall back cleanly.
func layoutCodecFromField[T any](field netplay.LayoutField) (LayoutCodec[T], bool) {
	t := reflect.TypeFor[T]()
	switch field.Type {
	case "f32":
		if t.Kind() == reflect.Float32 {
			return scalarFloat32LayoutCodec[T](field.Quant), true
		}
		if fields, ok := exportedFloatFields(t, 1); ok {
			return structFloatLayoutCodec[T](fields, field.Quant), true
		}
	case "vec2":
		if fields, ok := exportedFloatFields(t, 2); ok {
			return structFloatLayoutCodec[T](fields, field.Quant), true
		}
	case "vec3":
		if fields, ok := exportedFloatFields(t, 3); ok {
			return structFloatLayoutCodec[T](fields, field.Quant), true
		}
	case "quat":
		if fields, ok := exportedFloatFields(t, 4); ok {
			return structFloatLayoutCodec[T](fields, field.Quant), true
		}
	case "u8":
		if t.Kind() == reflect.Uint8 {
			return LayoutCodec[T]{
				Encode: func(v T) ([]byte, error) {
					return []byte{byte(reflect.ValueOf(v).Uint())}, nil
				},
				Decode: func(data []byte) (T, error) {
					var zero T
					if len(data) != 1 {
						return zero, fmt.Errorf("worldsync: u8 field %q expects 1 byte, got %d", field.Name, len(data))
					}
					rv := reflect.New(t).Elem()
					rv.SetUint(uint64(data[0]))
					return rv.Interface().(T), nil
				},
			}, true
		}
	case "uvarint":
		if isUnsignedInt(t.Kind()) {
			return LayoutCodec[T]{
				Encode: func(v T) ([]byte, error) {
					return binary.AppendUvarint(nil, reflect.ValueOf(v).Uint()), nil
				},
				Decode: func(data []byte) (T, error) {
					var zero T
					u, n := binary.Uvarint(data)
					if n <= 0 || n != len(data) {
						return zero, fmt.Errorf("worldsync: invalid uvarint for field %q", field.Name)
					}
					rv := reflect.New(t).Elem()
					if rv.OverflowUint(u) {
						return zero, fmt.Errorf("worldsync: uvarint %d overflows %s", u, t)
					}
					rv.SetUint(u)
					return rv.Interface().(T), nil
				},
			}, true
		}
	}
	return LayoutCodec[T]{}, false
}

func isUnsignedInt(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

type floatFieldInfo struct {
	index   []int
	float64 bool
}

func exportedFloatFields(t reflect.Type, want int) ([]floatFieldInfo, bool) {
	if t.Kind() != reflect.Struct {
		return nil, false
	}
	var fields []floatFieldInfo
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		switch f.Type.Kind() {
		case reflect.Float32:
			fields = append(fields, floatFieldInfo{index: f.Index, float64: false})
		case reflect.Float64:
			fields = append(fields, floatFieldInfo{index: f.Index, float64: true})
		default:
			return nil, false
		}
	}
	if len(fields) != want {
		return nil, false
	}
	return fields, true
}

func quantRange(q *netplay.LayoutQuantization) (minV, maxV float32, bits int, ok bool) {
	if q == nil || q.Min == nil || q.Max == nil || q.Bits < 1 || q.Bits > 32 {
		return 0, 0, 0, false
	}
	lo := float32(*q.Min)
	hi := float32(*q.Max)
	if !isFiniteFloat64(float64(lo)) || !isFiniteFloat64(float64(hi)) || lo >= hi {
		return 0, 0, 0, false
	}
	return lo, hi, q.Bits, true
}

func isFiniteFloat64(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func scalarFloat32LayoutCodec[T any](q *netplay.LayoutQuantization) LayoutCodec[T] {
	minV, maxV, bits, useQuant := quantRange(q)
	t := reflect.TypeFor[T]()
	return LayoutCodec[T]{
		Encode: func(v T) ([]byte, error) {
			f := float32(reflect.ValueOf(v).Float())
			if useQuant {
				u := wire.QuantizeFloat(f, minV, maxV, bits)
				return packQuantUint(nil, u, bits), nil
			}
			if !isFiniteFloat64(float64(f)) {
				return nil, fmt.Errorf("%w: non-finite float32 in layout payload", ErrMalformedPayload)
			}
			return binary.LittleEndian.AppendUint32(nil, math.Float32bits(f)), nil
		},
		Decode: func(data []byte) (T, error) {
			var zero T
			var f float32
			if useQuant {
				u, rest, err := unpackQuantUint(data, bits)
				if err != nil || len(rest) != 0 {
					return zero, fmt.Errorf("%w: invalid quantized float32 payload", ErrMalformedPayload)
				}
				f = wire.DequantizeFloat(u, minV, maxV, bits)
			} else {
				if len(data) != 4 {
					return zero, fmt.Errorf("%w: float32 expects 4 bytes, got %d", ErrMalformedPayload, len(data))
				}
				f = math.Float32frombits(binary.LittleEndian.Uint32(data))
				if !isFiniteFloat64(float64(f)) {
					return zero, fmt.Errorf("%w: non-finite float32 in layout payload", ErrMalformedPayload)
				}
			}
			rv := reflect.New(t).Elem()
			rv.SetFloat(float64(f))
			return rv.Interface().(T), nil
		},
	}
}

func structFloatLayoutCodec[T any](fields []floatFieldInfo, q *netplay.LayoutQuantization) LayoutCodec[T] {
	minV, maxV, bits, useQuant := quantRange(q)
	t := reflect.TypeFor[T]()
	return LayoutCodec[T]{
		Encode: func(v T) ([]byte, error) {
			rv := reflect.ValueOf(v)
			buf := make([]byte, 0, len(fields)*4)
			for _, fi := range fields {
				f := float32(rv.FieldByIndex(fi.index).Float())
				if useQuant {
					u := wire.QuantizeFloat(f, minV, maxV, bits)
					buf = packQuantUint(buf, u, bits)
				} else {
					if !isFiniteFloat64(float64(f)) {
						return nil, fmt.Errorf("%w: non-finite float32 in layout payload", ErrMalformedPayload)
					}
					buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(f))
				}
			}
			return buf, nil
		},
		Decode: func(data []byte) (T, error) {
			var zero T
			rv := reflect.New(t).Elem()
			src := data
			for _, fi := range fields {
				var f float32
				if useQuant {
					u, rest, err := unpackQuantUint(src, bits)
					if err != nil {
						return zero, err
					}
					src = rest
					f = wire.DequantizeFloat(u, minV, maxV, bits)
				} else {
					if len(src) < 4 {
						return zero, fmt.Errorf("%w: truncated float vector payload", ErrMalformedPayload)
					}
					f = math.Float32frombits(binary.LittleEndian.Uint32(src[:4]))
					if !isFiniteFloat64(float64(f)) {
						return zero, fmt.Errorf("%w: non-finite float32 in layout payload", ErrMalformedPayload)
					}
					src = src[4:]
				}
				rv.FieldByIndex(fi.index).SetFloat(float64(f))
			}
			if len(src) != 0 {
				return zero, fmt.Errorf("%w: trailing bytes in float vector payload", ErrMalformedPayload)
			}
			return rv.Interface().(T), nil
		},
	}
}

func packQuantUint(dst []byte, v uint32, bits int) []byte {
	switch {
	case bits <= 8:
		return append(dst, byte(v))
	case bits <= 16:
		return binary.LittleEndian.AppendUint16(dst, uint16(v))
	case bits <= 24:
		return append(dst, byte(v), byte(v>>8), byte(v>>16))
	default:
		return binary.LittleEndian.AppendUint32(dst, v)
	}
}

func unpackQuantUint(src []byte, bits int) (uint32, []byte, error) {
	var v uint32
	var rest []byte
	switch {
	case bits <= 8:
		if len(src) < 1 {
			return 0, nil, fmt.Errorf("%w: truncated quantized value", ErrMalformedPayload)
		}
		v, rest = uint32(src[0]), src[1:]
	case bits <= 16:
		if len(src) < 2 {
			return 0, nil, fmt.Errorf("%w: truncated quantized value", ErrMalformedPayload)
		}
		v, rest = uint32(binary.LittleEndian.Uint16(src[:2])), src[2:]
	case bits <= 24:
		if len(src) < 3 {
			return 0, nil, fmt.Errorf("%w: truncated quantized value", ErrMalformedPayload)
		}
		v, rest = uint32(src[0])|uint32(src[1])<<8|uint32(src[2])<<16, src[3:]
	default:
		if len(src) < 4 {
			return 0, nil, fmt.Errorf("%w: truncated quantized value", ErrMalformedPayload)
		}
		v, rest = binary.LittleEndian.Uint32(src[:4]), src[4:]
	}
	if bits < 32 && v > (uint32(1)<<bits)-1 {
		return 0, nil, fmt.Errorf("%w: quantized value %d exceeds %d bits", ErrMalformedPayload, v, bits)
	}
	return v, rest, nil
}

// buildDefaultInterpolator returns a reflection-cached interpolator for T based on mode.
// Float32/float64 scalars and structs with exported float32/float64 fields blend smoothly;
// 4-float structs with InterpolateSlerp use shortest-arc spherical linear interpolation;
// non-float fields step at alpha >= 0.5.
func buildDefaultInterpolator[T any](mode InterpolationMode) func(a, b T, alpha float32) T {
	if mode == "" || mode == InterpolateNone {
		return nil
	}
	if mode == InterpolateStep {
		return func(a, b T, alpha float32) T {
			if clampAlpha(float64(alpha)) < 0.5 {
				return a
			}
			return b
		}
	}
	t := reflect.TypeFor[T]()
	if mode == InterpolateSlerp {
		if fields, ok := exportedFloatFields(t, 4); ok {
			return func(a, b T, alpha float32) T {
				ra := reflect.ValueOf(a)
				rb := reflect.ValueOf(b)
				var qa, qb [4]float64
				for i, fi := range fields {
					qa[i] = ra.FieldByIndex(fi.index).Float()
					qb[i] = rb.FieldByIndex(fi.index).Float()
				}
				out := slerpQuat4(qa, qb, clampAlpha(float64(alpha)))
				dst := reflect.New(t).Elem()
				for i, fi := range fields {
					dst.FieldByIndex(fi.index).SetFloat(out[i])
				}
				return dst.Interface().(T)
			}
		}
	}
	isAngle := mode == InterpolateAngle
	if t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64 {
		return func(a, b T, alpha float32) T {
			af := reflect.ValueOf(a).Float()
			bf := reflect.ValueOf(b).Float()
			out := blendFloat64(af, bf, float64(alpha), isAngle)
			rv := reflect.New(t).Elem()
			rv.SetFloat(out)
			return rv.Interface().(T)
		}
	}
	if t.Kind() == reflect.Struct {
		var floatIndices [][]int
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			if f.Type.Kind() == reflect.Float32 || f.Type.Kind() == reflect.Float64 {
				floatIndices = append(floatIndices, f.Index)
			}
		}
		if len(floatIndices) > 0 {
			return func(a, b T, alpha float32) T {
				al := clampAlpha(float64(alpha))
				var base T
				if al < 0.5 {
					base = a
				} else {
					base = b
				}
				ra := reflect.ValueOf(a)
				rb := reflect.ValueOf(b)
				dst := reflect.New(t).Elem()
				dst.Set(reflect.ValueOf(base))
				for _, idx := range floatIndices {
					af := ra.FieldByIndex(idx).Float()
					bf := rb.FieldByIndex(idx).Float()
					dst.FieldByIndex(idx).SetFloat(blendFloat64(af, bf, al, isAngle))
				}
				return dst.Interface().(T)
			}
		}
	}
	return func(a, b T, alpha float32) T {
		if clampAlpha(float64(alpha)) < 0.5 {
			return a
		}
		return b
	}
}

func clampAlpha(alpha float64) float64 {
	if math.IsNaN(alpha) || alpha <= 0 {
		return 0
	}
	if alpha >= 1 {
		return 1
	}
	return alpha
}

func slerpQuat4(a, b [4]float64, alpha float64) [4]float64 {
	aNorm, aOK := normalizeQuat4(a)
	bNorm, bOK := normalizeQuat4(b)
	switch {
	case !aOK && !bOK:
		return [4]float64{0, 0, 0, 1}
	case !aOK:
		return bNorm
	case !bOK:
		return aNorm
	}
	dot := aNorm[0]*bNorm[0] + aNorm[1]*bNorm[1] + aNorm[2]*bNorm[2] + aNorm[3]*bNorm[3]
	if dot < 0 {
		dot = -dot
		for i := range bNorm {
			bNorm[i] = -bNorm[i]
		}
	}
	if dot > 0.9995 {
		var out [4]float64
		for i := range out {
			out[i] = aNorm[i] + (bNorm[i]-aNorm[i])*alpha
		}
		if norm, ok := normalizeQuat4(out); ok {
			return norm
		}
		return aNorm
	}
	if dot > 1 {
		dot = 1
	}
	theta0 := math.Acos(dot)
	theta := theta0 * alpha
	sinTheta0 := math.Sin(theta0)
	if sinTheta0 == 0 || !isFiniteFloat64(sinTheta0) {
		return aNorm
	}
	s0 := math.Cos(theta) - dot*math.Sin(theta)/sinTheta0
	s1 := math.Sin(theta) / sinTheta0
	var out [4]float64
	for i := range out {
		out[i] = s0*aNorm[i] + s1*bNorm[i]
	}
	if norm, ok := normalizeQuat4(out); ok {
		return norm
	}
	return aNorm
}

func normalizeQuat4(q [4]float64) ([4]float64, bool) {
	for _, v := range q {
		if !isFiniteFloat64(v) {
			return [4]float64{}, false
		}
	}
	sq := q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]
	if sq == 0 || !isFiniteFloat64(sq) {
		return [4]float64{}, false
	}
	inv := 1 / math.Sqrt(sq)
	return [4]float64{q[0] * inv, q[1] * inv, q[2] * inv, q[3] * inv}, true
}

func blendFloat64(a, b, alpha float64, angle bool) float64 {
	al := clampAlpha(alpha)
	aFinite := isFiniteFloat64(a)
	bFinite := isFiniteFloat64(b)
	switch {
	case !aFinite && !bFinite:
		return 0
	case !aFinite:
		return b
	case !bFinite:
		return a
	}
	if angle {
		diff := math.Remainder(b-a, 2*math.Pi)
		if !isFiniteFloat64(diff) {
			return a
		}
		res := a + diff*al
		if !isFiniteFloat64(res) {
			return a
		}
		return res
	}
	diff := b - a
	if !isFiniteFloat64(diff) {
		return a*(1-al) + b*al
	}
	res := a + diff*al
	if !isFiniteFloat64(res) {
		return a
	}
	return res
}
