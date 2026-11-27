package tools

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

func TestJSONTools(t *testing.T) {
	src := "{\"a\": [1, 2.50, {\"b\": \"<x>&\"}], \"big\": 12345678901234567890}"
	out, err := FormatJSON(src, "2")
	if err != nil || !strings.Contains(out, "\n  \"a\": [\n    1,") || !strings.Contains(out, "12345678901234567890") || !strings.Contains(out, `"<x>&"`) {
		t.Fatalf("format: %v\n%s", err, out)
	}
	min, err := MinifyJSON(out)
	if err != nil || min != `{"a":[1,2.50,{"b":"<x>&"}],"big":12345678901234567890}` {
		t.Fatalf("minify: %v %s", err, min)
	}
	if v := ValidateJSON("{\"a\":1}\n{\"a\":2}\n"); !v.Valid || v.Values != 2 || v.Root != "object" {
		t.Fatalf("ndjson %+v", v)
	}
	v := ValidateJSON("{\n  \"a\": 1,\n  \"b\": tru\n}")
	if v.Valid || v.Line != 3 {
		t.Fatalf("invalid %+v", v)
	}
	v = ValidateJSON("{\"a\": [1, 2")
	if v.Valid || v.Line != 1 {
		t.Fatalf("eof %+v", v)
	}
	if v := ValidateJSON("   "); v.Valid {
		t.Fatal("empty must be invalid")
	}
	if _, err := FormatJSON("{x}", "2"); err == nil || !strings.Contains(err.Error(), "tools.invalidJson") {
		t.Fatalf("expected error, got %v", err)
	}
	tab, _ := FormatJSON(`{"a":1}`, "tab")
	if tab != "{\n\t\"a\": 1\n}" {
		t.Fatalf("tab %q", tab)
	}
}

func TestXMLTools(t *testing.T) {
	src := `<?xml version="1.0"?><root a="1"><!-- c --><item id="1">Hello <b>wo rld</b></item><empty/><t>  keep me  </t></root>`
	out, err := FormatXML(src, "4")
	if err != nil || !strings.Contains(out, "\n    <item id=\"1\">") || !strings.Contains(out, "<empty/>") {
		t.Fatalf("format: %v\n%s", err, out)
	}
	min, err := MinifyXML(out)
	if err != nil || strings.Contains(min, "\n") || !strings.Contains(min, `<root a="1"><!-- c --><item id="1">`) {
		t.Fatalf("minify: %v\n%s", err, min)
	}
	m2, _ := MinifyXML(src)
	if !strings.Contains(m2, "<t>  keep me  </t>") {
		t.Fatalf("text not preserved: %s", m2)
	}
	if v := ValidateXML(src); !v.Valid || v.Root != "root" || v.Values != 5 {
		t.Fatalf("valid %+v", v)
	}
	v := ValidateXML("<a>\n  <b>\n</a>")
	if v.Valid || v.Line != 3 {
		t.Fatalf("mismatch %+v", v)
	}
	if v := ValidateXML("<a/><b/>"); v.Valid {
		t.Fatal("two roots must be invalid")
	}
	if v := ValidateXML("<a>&nbsp;&amp;</a>"); !v.Valid {
		t.Fatalf("entities %+v", v)
	}
}

func TestBcrypt(t *testing.T) {
	h, err := BcryptHash("sekret", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, cost, err := BcryptCompare(h, "sekret")
	if err != nil || !ok || cost != 4 {
		t.Fatalf("compare %v %d %v", ok, cost, err)
	}
	if ok, _, _ := BcryptCompare(h, "inne"); ok {
		t.Fatal("must not match")
	}
	if _, err := BcryptHash("x", 3); err == nil {
		t.Fatal("cost check")
	}
	if _, err := BcryptHash(strings.Repeat("a", 73), 4); err == nil {
		t.Fatal("length check")
	}
	if _, _, err := BcryptCompare("nope", "x"); err == nil {
		t.Fatal("bad hash")
	}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func pemPub(t *testing.T, k any) string {
	der, err := x509.MarshalPKIXPublicKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func TestJWT(t *testing.T) {
	payload := b64([]byte(`{"sub":"1","exp":1900000000}`))
	mk := func(alg string) string { return b64([]byte(`{"alg":"`+alg+`","typ":"JWT"}`)) + "." + payload }

	// HS256
	in := mk("HS256")
	m := hmac.New(sha256.New, []byte("tajne"))
	m.Write([]byte(in))
	tok := in + "." + b64(m.Sum(nil))
	if r, err := VerifyJWT(tok, "tajne", false); err != nil || !r.Valid || r.Alg != "HS256" {
		t.Fatalf("hs256 %+v %v", r, err)
	}
	if r, _ := VerifyJWT(tok, "zle", false); r.Valid {
		t.Fatal("hs256 wrong secret")
	}
	if r, _ := VerifyJWT(tok, base64.StdEncoding.EncodeToString([]byte("tajne")), true); !r.Valid {
		t.Fatal("hs256 base64 secret")
	}

	digest := func(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

	// RS256 / PS256
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	in = mk("RS256")
	sig, _ := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, digest(in))
	if r, err := VerifyJWT(in+"."+b64(sig), pemPub(t, &rk.PublicKey), false); err != nil || !r.Valid {
		t.Fatalf("rs256 %+v %v", r, err)
	}
	in = mk("PS256")
	sig, _ = rsa.SignPSS(rand.Reader, rk, crypto.SHA256, digest(in), nil)
	if r, err := VerifyJWT(in+"."+b64(sig), pemPub(t, &rk.PublicKey), false); err != nil || !r.Valid {
		t.Fatalf("ps256 %+v %v", r, err)
	}
	// RSA PUBLIC KEY (PKCS#1)
	p1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&rk.PublicKey)}))
	if r, _ := VerifyJWT(in+"."+b64(sig), p1, false); !r.Valid {
		t.Fatal("pkcs1 key")
	}

	// ES256
	ek, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	in = mk("ES256")
	r, s, _ := ecdsa.Sign(rand.Reader, ek, digest(in))
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	if res, err := VerifyJWT(in+"."+b64(raw), pemPub(t, &ek.PublicKey), false); err != nil || !res.Valid {
		t.Fatalf("es256 %+v %v", res, err)
	}
	if res, _ := VerifyJWT(in+"."+b64(raw[:63]), pemPub(t, &ek.PublicKey), false); res.Valid {
		t.Fatal("es256 short sig")
	}

	// EdDSA
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	in = mk("EdDSA")
	if res, err := VerifyJWT(in+"."+b64(ed25519.Sign(priv, []byte(in))), pemPub(t, pub), false); err != nil || !res.Valid {
		t.Fatalf("eddsa %+v %v", res, err)
	}

	// errors
	if _, err := VerifyJWT("abc", "k", false); err == nil {
		t.Fatal("format")
	}
	if _, err := VerifyJWT(mk("none")+".", "k", false); err == nil {
		t.Fatal("none")
	}
	if _, err := VerifyJWT(mk("RS256")+".AAAA", "not a key", false); err == nil {
		t.Fatal("bad key")
	}
	if _, err := VerifyJWT(mk("ES256")+".AAAA", pemPub(t, &rk.PublicKey), false); err == nil {
		t.Fatal("key type")
	}
}
