package storeverify

import (
	"crypto/x509"
	"encoding/pem"
	"sync"
)

// appleRootCAG3PEM is Apple Root CA - G3 (ECDSA P-384, valid 2014-04-30 to 2039-04-30 UTC).
// SHA-256 fingerprint: 63:34:3A:BF:B8:9A:6A:03:EB:B5:7E:9B:3F:5F:A7:BE:7C:4F:5C:75:6F:30:17:B3:A8:C4:88:C3:65:3E:91:79
const appleRootCAG3PEM = `-----BEGIN CERTIFICATE-----
MIICQzCCAcmgAwIBAgIILcX8iNLFS5UwCgYIKoZIzj0EAwMwZzEbMBkGA1UEAwwS
QXBwbGUgUm9vdCBDQSAtIEczMSYwJAYDVQQLDB1BcHBsZSBDZXJ0aWZpY2F0aW9u
IEF1dGhvcml0eTETMBEGA1UECgwKQXBwbGUgSW5jLjELMAkGA1UEBhMCVVMwHhcN
MTQwNDMwMTgxOTA2WhcNMzkwNDMwMTgxOTA2WjBnMRswGQYDVQQDDBJBcHBsZSBS
b290IENBIC0gRzMxJjAkBgNVBAsMHUFwcGxlIENlcnRpZmljYXRpb24gQXV0aG9y
aXR5MRMwEQYDVQQKDApBcHBsZSBJbmMuMQswCQYDVQQGEwJVUzB2MBAGByqGSM49
AgEGBSuBBAAiA2IABJjpLz1AcqTtkyJygRMc3RCV8cWjTnHcFBbZDuWmBSp3ZHtf
TjjTuxxEtX/1H7YyYl3J6YRbTzBPEVoA/VhYDKX1DyxNB0cTddqXl5dvMVztK517
IDvYuVTZXpmkOlEKMaNCMEAwHQYDVR0OBBYEFLuw3qFYM4iapIqZ3r6966/ayySr
MA8GA1UdEwEB/wQFMAMBAf8wDgYDVR0PAQH/BAQDAgEGMAoGCCqGSM49BAMDA2gA
MGUCMQCD6cHEFl4aXTQY2e3v9GwOAEZLuN+yRhHFD/3meoyhpmvOwgPUnPWTxnS4
at+qIxUCMG1mihDK1A3UT82NQz60imOlM27jbdoXt2QfyFMm+YhidDkLF1vLUagM
6BgD56KyKA==
-----END CERTIFICATE-----
`

var (
	defaultRootsOnce sync.Once
	defaultRootsPool *x509.CertPool
	defaultRootCert  *x509.Certificate
)

func initDefaultRoots() {
	defaultRootsOnce.Do(func() {
		block, _ := pem.Decode([]byte(appleRootCAG3PEM))
		if block == nil {
			panic("storeverify: embedded Apple Root CA - G3 PEM is invalid")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			panic("storeverify: parse embedded Apple Root CA - G3: " + err.Error())
		}
		pool := x509.NewCertPool()
		pool.AddCert(cert)
		defaultRootCert = cert
		defaultRootsPool = pool
	})
}

// DefaultRoots returns a fresh CertPool containing the embedded Apple Root CA - G3
// certificate used by AppStore when AppStore.Roots is nil.
func DefaultRoots() *x509.CertPool {
	initDefaultRoots()
	return defaultRootsPool.Clone()
}

// AppleRootCAG3 returns a parsed copy of the embedded Apple Root CA - G3 certificate.
func AppleRootCAG3() *x509.Certificate {
	initDefaultRoots()
	cert, err := x509.ParseCertificate(defaultRootCert.Raw)
	if err != nil {
		panic(err)
	}
	return cert
}
