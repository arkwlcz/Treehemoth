package tools

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"hash"
	"math/big"
	"strings"

	"treehemoth/internal/apperr"
)

// JWTVerification is the result of a signature check.
type JWTVerification struct {
	Valid bool   `json:"valid"`
	Alg   string `json:"alg"`
}

// B64URL decodes base64url with or without padding (standard base64 tolerated).
func B64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

func hashFor(alg string) (crypto.Hash, func() hash.Hash, bool) {
	switch alg[len(alg)-3:] {
	case "256":
		return crypto.SHA256, sha256.New, true
	case "384":
		return crypto.SHA384, sha512.New384, true
	case "512":
		return crypto.SHA512, sha512.New, true
	}
	return 0, nil, false
}

func parsePublicKey(key string) (any, error) {
	rest := []byte(strings.TrimSpace(key))
	blk, _ := pem.Decode(rest)
	if blk == nil {
		// bare base64 DER
		der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(key), ""))
		if err != nil {
			return nil, apperr.New("tools.jwtBadKey", "detail", "PEM block not found")
		}
		blk = &pem.Block{Type: "PUBLIC KEY", Bytes: der}
	}
	switch blk.Type {
	case "RSA PUBLIC KEY":
		k, err := x509.ParsePKCS1PublicKey(blk.Bytes)
		if err != nil {
			return nil, apperr.New("tools.jwtBadKey", "detail", err.Error())
		}
		return k, nil
	case "CERTIFICATE":
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			return nil, apperr.New("tools.jwtBadKey", "detail", err.Error())
		}
		return c.PublicKey, nil
	case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
		return nil, apperr.New("tools.jwtPrivateKey")
	}
	k, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		return nil, apperr.New("tools.jwtBadKey", "detail", err.Error())
	}
	return k, nil
}

// VerifyJWT checks the token signature. For HS* algorithms key is the shared
// secret (optionally base64 encoded); for RS*, PS*, ES* and EdDSA it is a PEM
// public key or certificate.
func VerifyJWT(token, key string, keyBase64 bool) (*JWTVerification, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, apperr.New("tools.jwtFormat")
	}
	hb, err := B64URL(parts[0])
	if err != nil {
		return nil, apperr.New("tools.jwtHeader", "detail", err.Error())
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(hb, &hdr); err != nil {
		return nil, apperr.New("tools.jwtHeader", "detail", err.Error())
	}
	res := &JWTVerification{Alg: hdr.Alg}
	sig, err := B64URL(parts[2])
	if err != nil {
		return nil, apperr.New("tools.jwtSignature", "detail", err.Error())
	}
	input := []byte(parts[0] + "." + parts[1])
	alg := hdr.Alg
	if alg == "" || strings.EqualFold(alg, "none") {
		return nil, apperr.New("tools.jwtNone")
	}
	if key == "" {
		return nil, apperr.New("tools.jwtNoKey")
	}

	if alg == "EdDSA" || alg == "Ed25519" {
		pk, err := parsePublicKey(key)
		if err != nil {
			return nil, err
		}
		ek, ok := pk.(ed25519.PublicKey)
		if !ok {
			return nil, apperr.New("tools.jwtKeyType", "alg", alg)
		}
		res.Valid = ed25519.Verify(ek, input, sig)
		return res, nil
	}

	if len(alg) != 5 {
		return nil, apperr.New("tools.jwtAlg", "alg", alg)
	}
	ch, hf, ok := hashFor(alg)
	if !ok {
		return nil, apperr.New("tools.jwtAlg", "alg", alg)
	}

	switch alg[:2] {
	case "HS":
		secret := []byte(key)
		if keyBase64 {
			if secret, err = B64URL(key); err != nil {
				return nil, apperr.New("tools.jwtBadKey", "detail", err.Error())
			}
		}
		m := hmac.New(hf, secret)
		m.Write(input)
		res.Valid = hmac.Equal(m.Sum(nil), sig)
		return res, nil
	}

	h := hf()
	h.Write(input)
	digest := h.Sum(nil)
	pk, err := parsePublicKey(key)
	if err != nil {
		return nil, err
	}
	switch alg[:2] {
	case "RS", "PS":
		rk, ok := pk.(*rsa.PublicKey)
		if !ok {
			return nil, apperr.New("tools.jwtKeyType", "alg", alg)
		}
		if alg[0] == 'R' {
			res.Valid = rsa.VerifyPKCS1v15(rk, ch, digest, sig) == nil
		} else {
			res.Valid = rsa.VerifyPSS(rk, ch, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthAuto}) == nil
		}
	case "ES":
		ek, ok := pk.(*ecdsa.PublicKey)
		if !ok {
			return nil, apperr.New("tools.jwtKeyType", "alg", alg)
		}
		n := (ek.Curve.Params().BitSize + 7) / 8
		if len(sig) != 2*n {
			res.Valid = false
			return res, nil
		}
		r := new(big.Int).SetBytes(sig[:n])
		s := new(big.Int).SetBytes(sig[n:])
		res.Valid = ecdsa.Verify(ek, digest, r, s)
	default:
		return nil, apperr.New("tools.jwtAlg", "alg", alg)
	}
	return res, nil
}
