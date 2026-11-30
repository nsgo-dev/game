package refs

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// LFSPointer is the object ID and byte size recorded by a Git LFS pointer.
type LFSPointer struct {
	// OID is the lowercase SHA-256 object ID.
	OID string
	// Size is the object's non-negative byte length.
	Size int64
}

// ParseLFSPointer parses a strict Git LFS pointer file: the version line, then the oid and size lines in that order, as the Git LFS specification sorts the keys. It returns false for ordinary files and malformed pointers.
func ParseLFSPointer(data []byte) (LFSPointer, bool) {
	lines := strings.Split(string(data), "\n")
	if len(lines) < 3 || lines[0] != "version https://git-lfs.github.com/spec/v1" {
		return LFSPointer{}, false
	}
	var p LFSPointer
	var haveOID, haveSize bool
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return LFSPointer{}, false
		}
		switch fields[0] {
		case "oid":
			if haveOID || haveSize || !strings.HasPrefix(fields[1], "sha256:") {
				return LFSPointer{}, false
			}
			p.OID = strings.TrimPrefix(fields[1], "sha256:")
			haveOID = true
		case "size":
			if haveSize || fields[1] == "" {
				return LFSPointer{}, false
			}
			n, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || n < 0 {
				return LFSPointer{}, false
			}
			p.Size = n
			haveSize = true
		default:
			return LFSPointer{}, false
		}
	}
	if !haveOID || !haveSize || len(p.OID) != sha256.Size*2 {
		return LFSPointer{}, false
	}
	if _, err := hex.DecodeString(p.OID); err != nil || p.OID != strings.ToLower(p.OID) {
		return LFSPointer{}, false
	}
	return p, true
}

// ContentSHA256 returns the lowercase SHA-256 digest of data.
func ContentSHA256(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
