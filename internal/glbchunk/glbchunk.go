// Package glbchunk frames a glTF 2.0 JSON document and its binary buffer as a GLB container, for the repository's GLB encoders (csg.EncodeGLB and scenemodel.ExportGLB).
package glbchunk

import (
	"encoding/binary"
	"fmt"
)

const (
	magic     uint32 = 0x46546C67 // "glTF"
	version2  uint32 = 2
	chunkJSON uint32 = 0x4E4F534A // "JSON"
	chunkBIN  uint32 = 0x004E4942 // "BIN\0"

	// maxSize is the largest GLB this package writes: the header's length field is a uint32, and readers such as pkg/gltf index the file with int32-safe offsets.
	maxSize = 1<<31 - 1
	// headerSize is the 12-byte file header plus one 8-byte chunk header.
	headerSize = 12 + 8
)

// Encode returns the GLB container of jsonDoc and bin: the 12-byte header, the JSON chunk padded with spaces to 4 bytes, and, when bin is not empty, the BIN chunk padded with zeros to 4 bytes. jsonDoc must be the document's UTF-8 JSON, whose buffers[0].byteLength is len(bin) when bin is not empty.
func Encode(jsonDoc, bin []byte) ([]byte, error) {
	// The bound leaves room for both chunk headers and up to 3 padding bytes per chunk, so total below never exceeds maxSize.
	if len(jsonDoc) > maxSize-headerSize-8-6 || len(bin) > maxSize-headerSize-8-6-len(jsonDoc) {
		return nil, fmt.Errorf("encoded GLB exceeds maximum size (%d bytes)", maxSize)
	}
	jsonLen := pad4(len(jsonDoc))
	binLen := pad4(len(bin))
	total := headerSize + jsonLen
	if binLen > 0 {
		total += 8 + binLen
	}
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, magic)
	out = binary.LittleEndian.AppendUint32(out, version2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))

	out = binary.LittleEndian.AppendUint32(out, uint32(jsonLen))
	out = binary.LittleEndian.AppendUint32(out, chunkJSON)
	out = append(out, jsonDoc...)
	for range jsonLen - len(jsonDoc) {
		out = append(out, ' ')
	}

	if binLen > 0 {
		out = binary.LittleEndian.AppendUint32(out, uint32(binLen))
		out = binary.LittleEndian.AppendUint32(out, chunkBIN)
		out = append(out, bin...)
		for range binLen - len(bin) {
			out = append(out, 0)
		}
	}
	return out, nil
}

func pad4(n int) int { return (n + 3) &^ 3 }
