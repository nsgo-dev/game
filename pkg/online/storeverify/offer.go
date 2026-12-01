package storeverify

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// invisibleSeparator is Unicode U+2063, the delimiter Apple requires between fields of
// a subscription promotional offer signature payload.
const invisibleSeparator = "\u2063"

// OfferKey holds an App Store Connect In-App Purchase key (.p8) used to sign subscription
// promotional offers with ES256.
type OfferKey struct {
	// KeyID is the key identifier assigned in App Store Connect (typically 10 characters).
	KeyID string
	// PrivateKey is the ECDSA P-256 private key from the App Store Connect .p8 file.
	PrivateKey *ecdsa.PrivateKey
}

// PromotionalOffer is a server-signed App Store subscription promotional offer.
// Its fields and JSON tags match NSGo's core.PromotionalOffer (without importing NSGo)
// so a game server can marshal it as JSON and a client can unmarshal it directly into
// core.PromotionalOffer for liveops.Purchases.BuyOffer.
type PromotionalOffer struct {
	ID        string `json:"id"`
	KeyID     string `json:"keyId"`
	Nonce     string `json:"nonce"`
	Signature []byte `json:"signature"`
	Timestamp int64  `json:"timestamp"`
}

// ParseOfferKey parses an App Store Connect In-App Purchase .p8 PEM private key (PKCS#8
// or SEC 1 EC private key) and pairs it with keyID. The key must use the P-256 curve.
func ParseOfferKey(keyID string, pemBytes []byte) (OfferKey, error) {
	keyID = strings.TrimSpace(keyID)
	if keyID == "" || strings.Contains(keyID, invisibleSeparator) {
		return OfferKey{}, fmt.Errorf("%w: KeyID is required", ErrInvalidOffer)
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return OfferKey{}, fmt.Errorf("%w: no PEM block found", ErrInvalidOffer)
	}

	var priv *ecdsa.PrivateKey
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ec, ok := k.(*ecdsa.PrivateKey)
		if !ok {
			return OfferKey{}, fmt.Errorf("%w: private key is not ECDSA", ErrInvalidOffer)
		}
		priv = ec
	} else if ec, ecErr := x509.ParseECPrivateKey(block.Bytes); ecErr == nil {
		priv = ec
	} else {
		return OfferKey{}, fmt.Errorf("%w: parse private key: %v", ErrInvalidOffer, err)
	}

	if priv.Curve != elliptic.P256() {
		return OfferKey{}, fmt.Errorf("%w: private key must use P-256 curve", ErrInvalidOffer)
	}
	return OfferKey{KeyID: keyID, PrivateKey: priv}, nil
}

// SignPromotionalOffer signs a StoreKit 2 subscription promotional offer for productID and
// offerID using Apple's In-App Purchase key (ES256, ASN.1 DER signature).
//
// appAccountToken is the UUID passed to StoreKit (for example accounts.AppAccountToken(accountID)),
// or "" if the purchase carries no account token; uppercase UUIDs are normalized to lowercase
// before signing as Apple requires.
func (a *AppStore) SignPromotionalOffer(key OfferKey, productID, offerID, appAccountToken string) (PromotionalOffer, error) {
	if a == nil || strings.TrimSpace(a.BundleID) == "" {
		return PromotionalOffer{}, fmt.Errorf("%w: BundleID is required", ErrInvalidConfig)
	}
	if strings.Contains(a.BundleID, invisibleSeparator) {
		return PromotionalOffer{}, fmt.Errorf("%w: BundleID contains separator character", ErrInvalidConfig)
	}
	if strings.TrimSpace(key.KeyID) == "" || strings.Contains(key.KeyID, invisibleSeparator) {
		return PromotionalOffer{}, fmt.Errorf("%w: KeyID is required", ErrInvalidOffer)
	}
	if !validP256PrivateKey(key.PrivateKey) {
		return PromotionalOffer{}, fmt.Errorf("%w: PrivateKey must be ECDSA P-256", ErrInvalidOffer)
	}
	if strings.TrimSpace(productID) == "" || strings.Contains(productID, invisibleSeparator) {
		return PromotionalOffer{}, fmt.Errorf("%w: productID is required", ErrInvalidOffer)
	}
	if strings.TrimSpace(offerID) == "" || strings.Contains(offerID, invisibleSeparator) {
		return PromotionalOffer{}, fmt.Errorf("%w: offerID is required", ErrInvalidOffer)
	}

	token := strings.ToLower(strings.TrimSpace(appAccountToken))
	if token != "" && !isUUID(token) {
		return PromotionalOffer{}, fmt.Errorf("%w: appAccountToken %q must be empty or a canonical UUID", ErrInvalidOffer, appAccountToken)
	}

	nonce, err := randomUUIDv4()
	if err != nil {
		return PromotionalOffer{}, fmt.Errorf("storeverify: generate nonce: %w", err)
	}
	timestamp := a.now().UnixMilli()

	payload := promotionalOfferPayload(a.BundleID, key.KeyID, productID, offerID, token, nonce, timestamp)
	digest := sha256.Sum256([]byte(payload))
	sig, err := ecdsa.SignASN1(rand.Reader, key.PrivateKey, digest[:])
	if err != nil {
		return PromotionalOffer{}, fmt.Errorf("storeverify: sign promotional offer: %w", err)
	}

	return PromotionalOffer{
		ID:        offerID,
		KeyID:     key.KeyID,
		Nonce:     nonce,
		Signature: sig,
		Timestamp: timestamp,
	}, nil
}

func validP256PrivateKey(k *ecdsa.PrivateKey) (ok bool) {
	if k == nil || k.Curve != elliptic.P256() {
		return false
	}
	// crypto/ecdsa.(*PrivateKey).Bytes validates the curve, public point, and scalar
	// without reading the deprecated D/X/Y fields, but panics if a caller passes a
	// half-initialized PrivateKey with nil big.Int fields.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, err := k.Bytes()
	return err == nil
}

// promotionalOfferPayload constructs the exact U+2063-delimited UTF-8 string Apple specifies
// for App Store subscription promotional offer signatures.
func promotionalOfferPayload(bundleID, keyID, productID, offerID, appAccountToken, nonce string, timestamp int64) string {
	return strings.Join([]string{
		bundleID,
		keyID,
		productID,
		offerID,
		strings.ToLower(appAccountToken),
		strings.ToLower(nonce),
		strconv.FormatInt(timestamp, 10),
	}, invisibleSeparator)
}

func randomUUIDv4() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[0:4]) + "-" +
		hex.EncodeToString(b[4:6]) + "-" +
		hex.EncodeToString(b[6:8]) + "-" +
		hex.EncodeToString(b[8:10]) + "-" +
		hex.EncodeToString(b[10:16]), nil
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
