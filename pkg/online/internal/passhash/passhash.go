// Package passhash hashes and verifies argon2id passwords in the PHC string format "$argon2id$v=19$m=...,t=...,p=...$salt$hash", shared by the account service's player passwords and the admin package's operator passwords.
package passhash

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Bounds of a hash's cost. Parse refuses a hash outside them, so a tampered record cannot make a check exhaust memory.
const (
	// MaxTime is the most passes over memory.
	MaxTime = 16
	// MaxMemoryKiB is the most memory one hash uses, in KiB: 4 GiB.
	MaxMemoryKiB = 4 << 20
	// MaxThreads is the most lanes.
	MaxThreads = 16
	// SaltLen is the length of the random salt Hash draws, in bytes.
	SaltLen = 16
	// KeyLen is the length of the hash Hash derives, in bytes.
	KeyLen = 32
)

// ErrFormat reports a string that is not an argon2id hash within the bounds above.
var ErrFormat = errors.New("passhash: malformed password hash")

// Params is the cost of a hash.
type Params struct {
	// Time is the number of passes over memory, 1 to MaxTime.
	Time uint32
	// MemoryKiB is the memory one hash uses, in KiB, from 8*Threads to MaxMemoryKiB.
	MemoryKiB uint32
	// Threads is the parallelism (lanes), 1 to MaxThreads.
	Threads uint8
}

// Valid reports whether p is within argon2id's limits and the bounds above.
func (p Params) Valid() bool {
	return p.Time >= 1 && p.Time <= MaxTime && p.Threads >= 1 && p.Threads <= MaxThreads && p.MemoryKiB >= 8*uint32(p.Threads) && p.MemoryKiB <= MaxMemoryKiB
}

// Hash returns the argon2id hash of password with cost p and a random salt read from r. The caller validates p and the password's length first.
func Hash(password string, p Params, r io.Reader) (string, error) {
	if !p.Valid() {
		return "", fmt.Errorf("passhash: cost m=%d,t=%d,p=%d out of bounds", p.MemoryKiB, p.Time, p.Threads)
	}
	salt := make([]byte, SaltLen)
	if _, err := io.ReadFull(r, salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.MemoryKiB, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify reports whether password matches encoded, comparing in constant time, and returns the cost the hash was made with. A malformed hash gives ErrFormat.
func Verify(password, encoded string) (bool, Params, error) {
	p, salt, want, err := parse(encoded)
	if err != nil {
		return false, Params{}, err
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, p, nil
}

// Cost returns the cost encoded was made with, or ErrFormat when it is not a well-formed argon2id hash within the bounds, without computing the hash.
func Cost(encoded string) (Params, error) {
	p, _, _, err := parse(encoded)
	return p, err
}

// parse splits a PHC-format argon2id hash, refusing costs outside the bounds.
func parse(encoded string) (Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return Params{}, nil, nil, ErrFormat
	}
	var p Params
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return Params{}, nil, nil, ErrFormat
	}
	for i, prefix := range []string{"m=", "t=", "p="} {
		v, ok := strings.CutPrefix(params[i], prefix)
		if !ok {
			return Params{}, nil, nil, ErrFormat
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != v {
			return Params{}, nil, nil, ErrFormat
		}
		switch i {
		case 0:
			p.MemoryKiB = uint32(n)
		case 1:
			p.Time = uint32(n)
		case 2:
			if n > 255 {
				return Params{}, nil, nil, ErrFormat
			}
			p.Threads = uint8(n)
		}
	}
	if !p.Valid() {
		return Params{}, nil, nil, ErrFormat
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return Params{}, nil, nil, ErrFormat
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 64 {
		return Params{}, nil, nil, ErrFormat
	}
	return p, salt, key, nil
}
