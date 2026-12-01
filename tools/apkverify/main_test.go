package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"strings"
	"testing"
	"time"
)

func makeCert(t *testing.T, subject pkix.Name) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               subject,
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return priv, cert
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func lenPrefixed(b []byte) []byte {
	out := make([]byte, 4+len(b))
	binary.LittleEndian.PutUint32(out[:4], uint32(len(b)))
	copy(out[4:], b)
	return out
}

func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
func u64(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

func joinBytes(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func signAPK(t *testing.T, rawZip []byte, priv *rsa.PrivateKey, cert *x509.Certificate) []byte {
	t.Helper()
	eocd, err := findEndOfDirectory(rawZip)
	if err != nil {
		t.Fatal(err)
	}
	cdOffset := int(binary.LittleEndian.Uint32(rawZip[eocd+16:]))
	digest, err := computeContentDigest(sigRSAPKCS1WithSHA256, rawZip[:cdOffset], rawZip[cdOffset:eocd], rawZip[eocd:])
	if err != nil {
		t.Fatal(err)
	}
	signedData := joinBytes(
		lenPrefixed(lenPrefixed(joinBytes(u32(sigRSAPKCS1WithSHA256), lenPrefixed(digest)))),
		lenPrefixed(lenPrefixed(cert.Raw)),
		lenPrefixed(nil),
	)
	h := sha256.Sum256(signedData)
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	signer := joinBytes(
		lenPrefixed(signedData),
		lenPrefixed(lenPrefixed(joinBytes(u32(sigRSAPKCS1WithSHA256), lenPrefixed(sig)))),
		lenPrefixed(pubDER),
	)
	v2Value := lenPrefixed(lenPrefixed(signer))
	pair := joinBytes(u64(uint64(4+len(v2Value))), u32(v2SigningBlockID), v2Value)
	blockSize := uint64(len(pair) + 8 + len(apkSigBlockMagic))
	block := joinBytes(u64(blockSize), pair, u64(blockSize), []byte(apkSigBlockMagic))

	out := make([]byte, 0, len(rawZip)+len(block))
	out = append(out, rawZip[:cdOffset]...)
	out = append(out, block...)
	out = append(out, rawZip[cdOffset:]...)
	eocd += len(block)
	binary.LittleEndian.PutUint32(out[eocd+16:], uint32(cdOffset+len(block)))
	return out
}

func TestVerifyBytesReleaseAndUpgradeKey(t *testing.T) {
	priv, cert := makeCert(t, pkix.Name{
		CommonName:   "NSGo Game Samples",
		Organization: []string{"NSGo"},
	})
	sum := sha256.Sum256(cert.Raw)
	wantFP := hex.EncodeToString(sum[:])

	apkV1 := signAPK(t, makeZip(t, map[string]string{
		"AndroidManifest.xml": "v1-manifest",
		"assets/level1.tmj":   "{}",
	}), priv, cert)
	apkV2 := signAPK(t, makeZip(t, map[string]string{
		"AndroidManifest.xml": "v2-manifest",
		"assets/level1.tmj":   `{"version":2}`,
	}), priv, cert)

	res1, err := VerifyBytes(apkV1, Options{})
	if err != nil {
		t.Fatalf("v1 release APK failed: %v", err)
	}
	res2, err := VerifyBytes(apkV2, Options{ExpectedSHA256: strings.ToUpper(wantFP)})
	if err != nil {
		t.Fatalf("v2 release APK failed: %v", err)
	}
	if res1.SHA256 != wantFP || res2.SHA256 != res1.SHA256 {
		t.Fatalf("fingerprints differ: v1=%s v2=%s want=%s", res1.SHA256, res2.SHA256, wantFP)
	}

	if _, err := VerifyBytes(apkV1, Options{ExpectedSHA256: strings.Repeat("00", 32)}); err == nil || !strings.Contains(err.Error(), "does not match expected") {
		t.Fatalf("wrong expected-sha256: got %v, want mismatch error", err)
	}
}

func TestVerifyBytesRefusesDebugKey(t *testing.T) {
	priv, cert := makeCert(t, pkix.Name{
		CommonName:   "Android Debug",
		Organization: []string{"Android"},
		Country:      []string{"US"},
	})
	apk := signAPK(t, makeZip(t, map[string]string{"AndroidManifest.xml": "debug"}), priv, cert)

	if _, err := VerifyBytes(apk, Options{}); err == nil || !strings.Contains(err.Error(), "refusing debug-signed APK") {
		t.Fatalf("debug APK without AllowDebug: got %v, want refusal", err)
	}
	if _, err := VerifyBytes(apk, Options{AllowDebug: true}); err != nil {
		t.Fatalf("debug APK with AllowDebug: %v", err)
	}
}

func TestVerifyBytesDetectsUnsignedAndTamperedAPK(t *testing.T) {
	unsigned := makeZip(t, map[string]string{"AndroidManifest.xml": "unsigned"})
	if _, err := VerifyBytes(unsigned, Options{AllowDebug: true}); err == nil {
		t.Fatal("unsigned ZIP passed verification")
	}

	priv, cert := makeCert(t, pkix.Name{CommonName: "NSGo Release"})
	signed := signAPK(t, unsigned, priv, cert)
	tampered := append([]byte(nil), signed...)
	tampered[0] ^= 0xff
	if _, err := VerifyBytes(tampered, Options{}); err == nil || !strings.Contains(err.Error(), "content digest mismatch") {
		t.Fatalf("tampered APK: got %v, want content digest mismatch", err)
	}
}
