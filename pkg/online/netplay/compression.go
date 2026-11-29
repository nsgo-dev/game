package netplay

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
)

// CompressionConfig controls optional payload deflate compression.
type CompressionConfig struct {
	MinSize     int
	MaxInflated int
	Level       int
}

// Validate reports an error unless MinSize and MaxInflated are non-negative and Level is a deflate level from 0 to 9.
func (c CompressionConfig) Validate() error {
	if c.MinSize < 0 || c.MaxInflated < 0 {
		return fmt.Errorf("netplay: invalid compression limits")
	}
	if c.Level < 0 || c.Level > 9 {
		return fmt.Errorf("netplay: invalid compression level")
	}
	return nil
}

// CompressPayload compresses payload when it meets MinSize, returning compressed flag.
func CompressPayload(c CompressionConfig, p []byte) ([]byte, bool, error) {
	if err := c.Validate(); err != nil {
		return nil, false, err
	}
	if len(p) < c.MinSize {
		return append([]byte(nil), p...), false, nil
	}
	level := c.Level
	if level == 0 {
		level = flate.DefaultCompression
	}
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, level)
	if _, err := w.Write(p); err != nil {
		return nil, false, err
	}
	if err := w.Close(); err != nil {
		return nil, false, err
	}
	if b.Len() >= len(p) {
		return append([]byte(nil), p...), false, nil
	}
	return b.Bytes(), true, nil
}

// DecompressPayload inflates a compressed payload with an output cap.
func DecompressPayload(p []byte, max int) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(p))
	defer r.Close()
	var b bytes.Buffer
	if max > 0 {
		_, err := io.CopyN(&b, r, int64(max)+1)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if b.Len() > max {
			return nil, fmt.Errorf("netplay: inflated payload exceeds cap")
		}
	} else if _, err := io.Copy(&b, r); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
