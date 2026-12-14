package isapi

import (
	"context"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/beevik/etree"
)

// Activation of a factory-new (or factory-reset) device. None of these
// endpoints need authentication. The handshake, as implemented by Hikvision's
// web UI and SADP tool:
//
//  1. POST /ISAPI/Security/challenge with an RSA-1024 public modulus, encoded
//     as base64(lowercase hex(modulus)); the exponent is implicitly 65537.
//  2. The device answers with a random key, RSA-encrypted (PKCS#1 v1.5) and
//     encoded as base64(hex(ciphertext)). It decrypts to a hex string whose
//     bytes are the AES key.
//  3. PUT /ISAPI/System/activate with the password: AES-ECB over
//     (first 16 chars of the random key's hex string || password, zero-padded
//     to a multiple of 16), encoded as base64(lowercase hex(ciphertext)).

// ActivationStatus reports whether the device has an admin password yet.
func (c *Client) ActivationStatus(ctx context.Context) (bool, error) {
	_, b, err := c.doRaw(ctx, http.MethodGet, "/SDK/activateStatus", nil)
	if err != nil {
		return false, err
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(b); err != nil || doc.Root() == nil {
		return false, fmt.Errorf("GET /SDK/activateStatus: unexpected body")
	}
	v, ok := Text(doc.Root(), "Activated")
	if !ok {
		return false, fmt.Errorf("GET /SDK/activateStatus: no <Activated> element")
	}
	return v == "true", nil
}

// Activate sets the admin password on an unactivated device to the client's
// configured password.
func (c *Client) Activate(ctx context.Context) error {
	if len(c.password) < 8 || len(c.password) > 16 {
		return fmt.Errorf("activation password must be 8-16 characters (Hikvision limit), got %d", len(c.password))
	}
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		return err
	}
	pub := fmt.Sprintf("%0256x", key.N)
	body := `<?xml version="1.0" encoding="UTF-8"?><PublicKey><key>` +
		base64.StdEncoding.EncodeToString([]byte(pub)) + `</key></PublicKey>`
	_, b, err := c.doRaw(ctx, http.MethodPost, "/ISAPI/Security/challenge", []byte(body))
	if err != nil {
		return err
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(b); err != nil || doc.Root() == nil {
		return fmt.Errorf("challenge: unexpected body")
	}
	enc, ok := Text(doc.Root(), "key")
	if !ok {
		return fmt.Errorf("challenge: no <key> in response")
	}
	ct, err := decodeChallenge(enc)
	if err != nil {
		return err
	}
	plain, err := rsa.DecryptPKCS1v15(nil, key, ct)
	if err != nil {
		return fmt.Errorf("challenge: RSA decrypt: %w", err)
	}
	randomHex := strings.TrimSpace(string(plain))
	aesKey, err := hex.DecodeString(randomHex)
	if err != nil || (len(aesKey) != 16 && len(aesKey) != 24 && len(aesKey) != 32) || len(randomHex) < 16 {
		return fmt.Errorf("challenge: random key is not a 128/192/256-bit hex string")
	}
	enc2, err := EncryptActivationPassword(aesKey, randomHex, c.password)
	if err != nil {
		return err
	}
	body = `<?xml version="1.0" encoding="UTF-8"?><ActivateInfo><password>` + enc2 + `</password></ActivateInfo>`
	code, b, err := c.doRaw(ctx, http.MethodPut, "/ISAPI/System/activate", []byte(body))
	if err != nil {
		return err
	}
	return checkStatus(http.MethodPut, "/ISAPI/System/activate", code, b)
}

// decodeChallenge accepts base64(hex(ct)) as documented, or bare hex.
func decodeChallenge(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		if ct, err := hex.DecodeString(strings.TrimSpace(string(raw))); err == nil {
			return ct, nil
		}
	}
	if ct, err := hex.DecodeString(s); err == nil {
		return ct, nil
	}
	return nil, fmt.Errorf("challenge: key is neither base64(hex) nor hex")
}

// EncryptActivationPassword builds the <password> value for /ISAPI/System/activate.
// Exported for tests (a fake device decrypts it with the same scheme).
func EncryptActivationPassword(aesKey []byte, randomHex, password string) (string, error) {
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return "", err
	}
	pt := []byte(randomHex[:16] + password)
	if r := len(pt) % aes.BlockSize; r != 0 {
		pt = append(pt, make([]byte, aes.BlockSize-r)...) // zero padding, as the device expects
	}
	out := make([]byte, len(pt))
	for i := 0; i < len(pt); i += aes.BlockSize { // ECB: each block independently
		block.Encrypt(out[i:i+aes.BlockSize], pt[i:i+aes.BlockSize])
	}
	return base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(out))), nil
}
