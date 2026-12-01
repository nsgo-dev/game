// Command apkverify verifies Android APK Signature Scheme v2 signatures and
// refuses APKs signed with generated debug keys before release publishing.
package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"
)

const (
	zipEndOfDirectorySig = 0x06054b50
	v2SigningBlockID     = 0x7109871a
	apkSigBlockMagic     = "APK Sig Block 42"
	chunkSize            = 1 << 20

	sigRSAPSSWithSHA256   = 0x0101
	sigRSAPSSWithSHA512   = 0x0102
	sigRSAPKCS1WithSHA256 = 0x0103
	sigRSAPKCS1WithSHA512 = 0x0104
	sigECDSAWithSHA256    = 0x0201
	sigECDSAWithSHA512    = 0x0202
)

// Result summarizes the verified leaf signing certificate of an APK.
type Result struct {
	Cert   *x509.Certificate
	SHA256 string
}

// Options configures VerifyBytes and VerifyFile.
type Options struct {
	AllowDebug     bool
	ExpectedSHA256 string
}

func main() {
	var opts Options
	flag.BoolVar(&opts.AllowDebug, "allow-debug", false, "allow APKs signed with a generated Android Debug certificate (for dry-run checks only)")
	flag.StringVar(&opts.ExpectedSHA256, "expected-sha256", "", "optional expected leaf signing certificate SHA-256 fingerprint (hex, colons ignored)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/apkverify [flags] <apk>...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	failed := false
	for _, path := range flag.Args() {
		res, err := VerifyFile(path, opts)
		if err != nil {
			failed = true
			fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(path), err)
			continue
		}
		fmt.Printf("%s: verified APK v2 signature (subject=%q, sha256=%s)\n", filepath.Base(path), res.Cert.Subject.String(), res.SHA256)
	}
	if failed {
		os.Exit(1)
	}
}

// VerifyFile reads path and verifies its APK Signature Scheme v2 signature.
func VerifyFile(path string, opts Options) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return VerifyBytes(data, opts)
}

// VerifyBytes verifies the APK Signature Scheme v2 signature of an APK image.
func VerifyBytes(data []byte, opts Options) (*Result, error) {
	eocd, err := findEndOfDirectory(data)
	if err != nil {
		return nil, err
	}
	cdSize := uint64(binary.LittleEndian.Uint32(data[eocd+12:]))
	cdOffset := uint64(binary.LittleEndian.Uint32(data[eocd+16:]))
	if cdOffset+cdSize != uint64(eocd) {
		return nil, fmt.Errorf("central directory (%d+%d) does not end at EOCD (%d)", cdOffset, cdSize, eocd)
	}
	if cdOffset < 32 {
		return nil, errors.New("APK has no APK Signing Block before the central directory")
	}

	magicStart := cdOffset - uint64(len(apkSigBlockMagic))
	if string(data[magicStart:cdOffset]) != apkSigBlockMagic {
		return nil, errors.New("APK has no APK Signature Scheme v2 signing block")
	}
	footerSize := binary.LittleEndian.Uint64(data[magicStart-8 : magicStart])
	if footerSize < 24 || footerSize > cdOffset-8 {
		return nil, fmt.Errorf("invalid APK Signing Block size %d", footerSize)
	}
	blockStart := cdOffset - (footerSize + 8)
	headerSize := binary.LittleEndian.Uint64(data[blockStart : blockStart+8])
	if headerSize != footerSize {
		return nil, fmt.Errorf("APK Signing Block header size %d does not match footer size %d", headerSize, footerSize)
	}

	pairs := data[blockStart+8 : magicStart-8]
	v2Block, err := findV2Block(pairs)
	if err != nil {
		return nil, err
	}

	signersSeq, err := readSingleLenPrefixed(v2Block)
	if err != nil {
		return nil, fmt.Errorf("v2 signers: %w", err)
	}
	signers, err := readAllLenPrefixed(signersSeq)
	if err != nil {
		return nil, fmt.Errorf("v2 signer list: %w", err)
	}
	if len(signers) == 0 {
		return nil, errors.New("APK v2 signing block contains no signers")
	}

	// Build EOCD copy with central directory offset pointing to the signing block start.
	eocdForDigest := append([]byte(nil), data[eocd:]...)
	binary.LittleEndian.PutUint32(eocdForDigest[16:], uint32(blockStart))
	sections := [][]byte{data[:blockStart], data[cdOffset:eocd], eocdForDigest}

	wantFP := normalizeHex(opts.ExpectedSHA256)
	if opts.ExpectedSHA256 != "" && len(wantFP) != 64 {
		return nil, fmt.Errorf("expected-sha256 must be 64 hex characters, got %d", len(wantFP))
	}

	var firstResult *Result
	for i, signer := range signers {
		res, err := verifySigner(signer, sections, opts.AllowDebug, wantFP)
		if err != nil {
			return nil, fmt.Errorf("signer %d: %w", i, err)
		}
		if firstResult == nil {
			firstResult = res
		}
	}
	return firstResult, nil
}

func verifySigner(signer []byte, sections [][]byte, allowDebug bool, wantFP string) (*Result, error) {
	r := bytes.NewReader(signer)
	signedData, err := readLenPrefixed(r)
	if err != nil {
		return nil, fmt.Errorf("signed data: %w", err)
	}
	sigsRaw, err := readLenPrefixed(r)
	if err != nil {
		return nil, fmt.Errorf("signatures: %w", err)
	}
	pubKeyDER, err := readLenPrefixed(r)
	if err != nil {
		return nil, fmt.Errorf("public key: %w", err)
	}
	if r.Len() != 0 {
		return nil, errors.New("unexpected trailing bytes in signer block")
	}

	pubKey, err := x509.ParsePKIXPublicKey(pubKeyDER)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}

	sigItems, err := readAllLenPrefixed(sigsRaw)
	if err != nil {
		return nil, fmt.Errorf("parse signatures: %w", err)
	}
	if len(sigItems) == 0 {
		return nil, errors.New("signer has no signatures")
	}

	verifiedAlgs := make(map[uint32]bool)
	for _, item := range sigItems {
		sr := bytes.NewReader(item)
		var alg uint32
		if err := binary.Read(sr, binary.LittleEndian, &alg); err != nil {
			return nil, fmt.Errorf("signature algorithm: %w", err)
		}
		sigBytes, err := readLenPrefixed(sr)
		if err != nil {
			return nil, fmt.Errorf("signature bytes: %w", err)
		}
		if sr.Len() != 0 {
			return nil, errors.New("unexpected trailing bytes in signature entry")
		}
		supported, err := verifySignature(pubKey, alg, signedData, sigBytes)
		if err != nil {
			return nil, fmt.Errorf("signature 0x%04x: %w", alg, err)
		}
		if supported {
			verifiedAlgs[alg] = true
		}
	}
	if len(verifiedAlgs) == 0 {
		return nil, errors.New("no supported signature algorithm found")
	}

	// Parse signedData: digests, certificates, additionalAttributes.
	sdr := bytes.NewReader(signedData)
	digestsRaw, err := readLenPrefixed(sdr)
	if err != nil {
		return nil, fmt.Errorf("digests: %w", err)
	}
	certsRaw, err := readLenPrefixed(sdr)
	if err != nil {
		return nil, fmt.Errorf("certificates: %w", err)
	}
	if _, err := readLenPrefixed(sdr); err != nil {
		return nil, fmt.Errorf("additional attributes: %w", err)
	}

	digestItems, err := readAllLenPrefixed(digestsRaw)
	if err != nil {
		return nil, fmt.Errorf("parse digests: %w", err)
	}
	digests := make(map[uint32][]byte, len(digestItems))
	for _, item := range digestItems {
		dr := bytes.NewReader(item)
		var alg uint32
		if err := binary.Read(dr, binary.LittleEndian, &alg); err != nil {
			return nil, fmt.Errorf("digest algorithm: %w", err)
		}
		d, err := readLenPrefixed(dr)
		if err != nil {
			return nil, fmt.Errorf("digest bytes: %w", err)
		}
		if dr.Len() != 0 {
			return nil, errors.New("unexpected trailing bytes in digest entry")
		}
		digests[alg] = d
	}

	for alg := range verifiedAlgs {
		wantDigest, ok := digests[alg]
		if !ok {
			return nil, fmt.Errorf("missing content digest for verified signature algorithm 0x%04x", alg)
		}
		gotDigest, err := computeContentDigest(alg, sections...)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(gotDigest, wantDigest) {
			return nil, fmt.Errorf("content digest mismatch for algorithm 0x%04x", alg)
		}
	}

	certItems, err := readAllLenPrefixed(certsRaw)
	if err != nil {
		return nil, fmt.Errorf("parse certificates: %w", err)
	}
	if len(certItems) == 0 {
		return nil, errors.New("signer has no certificates")
	}
	cert, err := x509.ParseCertificate(certItems[0])
	if err != nil {
		return nil, fmt.Errorf("parse leaf certificate: %w", err)
	}
	certPubDER, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("marshal certificate public key: %w", err)
	}
	if !bytes.Equal(certPubDER, pubKeyDER) {
		return nil, errors.New("leaf certificate public key does not match signer public key")
	}

	if !allowDebug && IsDebugCertificate(cert) {
		return nil, fmt.Errorf("refusing debug-signed APK (certificate subject %q); sign with the Android release keystore", cert.Subject.String())
	}

	sum := sha256.Sum256(cert.Raw)
	fp := hex.EncodeToString(sum[:])
	if wantFP != "" && fp != wantFP {
		return nil, fmt.Errorf("signing certificate SHA-256 %s does not match expected %s", fp, wantFP)
	}

	return &Result{Cert: cert, SHA256: fp}, nil
}

// IsDebugCertificate reports whether cert matches a generated Android debug signing identity.
func IsDebugCertificate(cert *x509.Certificate) bool {
	if cert == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(cert.Subject.CommonName), "Android Debug")
}

func verifySignature(pubKey any, alg uint32, signedData, sig []byte) (bool, error) {
	switch alg {
	case sigRSAPKCS1WithSHA256:
		rsaPub, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected RSA public key, got %T", pubKey)
		}
		h := sha256.Sum256(signedData)
		return true, rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, h[:], sig)
	case sigRSAPKCS1WithSHA512:
		rsaPub, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected RSA public key, got %T", pubKey)
		}
		h := sha512.Sum512(signedData)
		return true, rsa.VerifyPKCS1v15(rsaPub, crypto.SHA512, h[:], sig)
	case sigRSAPSSWithSHA256:
		rsaPub, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected RSA public key, got %T", pubKey)
		}
		h := sha256.Sum256(signedData)
		return true, rsa.VerifyPSS(rsaPub, crypto.SHA256, h[:], sig, &rsa.PSSOptions{SaltLength: 32, Hash: crypto.SHA256})
	case sigRSAPSSWithSHA512:
		rsaPub, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected RSA public key, got %T", pubKey)
		}
		h := sha512.Sum512(signedData)
		return true, rsa.VerifyPSS(rsaPub, crypto.SHA512, h[:], sig, &rsa.PSSOptions{SaltLength: 64, Hash: crypto.SHA512})
	case sigECDSAWithSHA256:
		ecPub, ok := pubKey.(*ecdsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected ECDSA public key, got %T", pubKey)
		}
		h := sha256.Sum256(signedData)
		if !ecdsa.VerifyASN1(ecPub, h[:], sig) {
			return true, errors.New("ECDSA SHA-256 signature verification failed")
		}
		return true, nil
	case sigECDSAWithSHA512:
		ecPub, ok := pubKey.(*ecdsa.PublicKey)
		if !ok {
			return true, fmt.Errorf("expected ECDSA public key, got %T", pubKey)
		}
		h := sha512.Sum512(signedData)
		if !ecdsa.VerifyASN1(ecPub, h[:], sig) {
			return true, errors.New("ECDSA SHA-512 signature verification failed")
		}
		return true, nil
	default:
		return false, nil
	}
}

func computeContentDigest(alg uint32, sections ...[]byte) ([]byte, error) {
	var newHash func() hash.Hash
	switch alg {
	case sigRSAPSSWithSHA256, sigRSAPKCS1WithSHA256, sigECDSAWithSHA256:
		newHash = sha256.New
	case sigRSAPSSWithSHA512, sigRSAPKCS1WithSHA512, sigECDSAWithSHA512:
		newHash = sha512.New
	default:
		return nil, fmt.Errorf("unsupported digest algorithm 0x%04x", alg)
	}

	totalChunks := 0
	for _, s := range sections {
		totalChunks += (len(s) + chunkSize - 1) / chunkSize
	}
	top := newHash()
	var header [5]byte
	header[0] = 0x5a
	binary.LittleEndian.PutUint32(header[1:], uint32(totalChunks))
	top.Write(header[:])

	var chunkHdr [5]byte
	chunkHdr[0] = 0xa5
	for _, s := range sections {
		for len(s) > 0 {
			n := min(len(s), chunkSize)
			ch := newHash()
			binary.LittleEndian.PutUint32(chunkHdr[1:], uint32(n))
			ch.Write(chunkHdr[:])
			ch.Write(s[:n])
			top.Write(ch.Sum(nil))
			s = s[n:]
		}
	}
	return top.Sum(nil), nil
}

func findV2Block(pairs []byte) ([]byte, error) {
	var found []byte
	pos := 0
	for pos < len(pairs) {
		if len(pairs)-pos < 12 {
			return nil, errors.New("truncated ID-value pair in APK Signing Block")
		}
		pairLen := binary.LittleEndian.Uint64(pairs[pos : pos+8])
		pos += 8
		if pairLen < 4 || pairLen > uint64(len(pairs)-pos) {
			return nil, fmt.Errorf("invalid ID-value pair length %d", pairLen)
		}
		id := binary.LittleEndian.Uint32(pairs[pos : pos+4])
		val := pairs[pos+4 : pos+int(pairLen)]
		pos += int(pairLen)
		if id == v2SigningBlockID {
			if found != nil {
				return nil, errors.New("APK Signing Block contains duplicate v2 signature blocks")
			}
			found = val
		}
	}
	if found == nil {
		return nil, errors.New("APK Signing Block has no v2 signature (0x7109871a)")
	}
	return found, nil
}

func findEndOfDirectory(data []byte) (int, error) {
	const record = 22
	for i := len(data) - record; i >= 0 && i >= len(data)-record-0xffff; i-- {
		if binary.LittleEndian.Uint32(data[i:]) != zipEndOfDirectorySig {
			continue
		}
		if int(binary.LittleEndian.Uint16(data[i+20:])) == len(data)-i-record {
			return i, nil
		}
	}
	return 0, errors.New("no ZIP end of central directory record")
}

func readLenPrefixed(r *bytes.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if int(n) > r.Len() {
		return nil, fmt.Errorf("length %d exceeds remaining %d bytes", n, r.Len())
	}
	if n == 0 {
		return nil, nil
	}
	buf := make([]byte, n)
	if _, err := r.Read(buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func readSingleLenPrefixed(b []byte) ([]byte, error) {
	r := bytes.NewReader(b)
	v, err := readLenPrefixed(r)
	if err != nil {
		return nil, err
	}
	if r.Len() != 0 {
		return nil, errors.New("unexpected trailing bytes")
	}
	return v, nil
}

func readAllLenPrefixed(b []byte) ([][]byte, error) {
	r := bytes.NewReader(b)
	var out [][]byte
	for r.Len() > 0 {
		v, err := readLenPrefixed(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func normalizeHex(s string) string {
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, " ", "")
	return strings.ToLower(strings.TrimSpace(s))
}
