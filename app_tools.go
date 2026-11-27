package main

import (
	"os"
	"strings"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
	"treehemoth/internal/tools"
)

// ---------- exploring pasted text / clipboard

// OpenText writes text to a temporary file and opens it for exploring.
// formatID may be "" for auto-detection; name is shown instead of the file name.
func (a *App) OpenText(text, formatID, name string) (*DocumentInfo, error) {
	if strings.TrimSpace(text) == "" {
		return nil, apperr.New("clipboard.empty")
	}
	var f format.Format
	if formatID != "" {
		f = format.ByID(formatID)
	} else {
		head := text
		if len(head) > 4096 {
			head = head[:4096]
		}
		f = format.Detect("", []byte(head))
	}
	if f == nil {
		return nil, apperr.New("clipboard.unknownFormat")
	}
	ext := ".txt"
	if exts := f.Extensions(); len(exts) > 0 {
		ext = exts[0]
	}
	tf, err := os.CreateTemp("", "treehemoth-*"+ext)
	if err != nil {
		return nil, apperr.New("file.write", "path", os.TempDir(), "detail", err.Error())
	}
	_, werr := tf.WriteString(text)
	cerr := tf.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tf.Name())
		return nil, apperr.New("file.write", "path", tf.Name(), "detail", werr.Error())
	}
	a.cancelJob()
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.openLocked(tf.Name(), f.ID()); err != nil {
		os.Remove(tf.Name())
		return nil, err
	}
	a.temp = true
	a.displayName = name
	return a.infoLocked(), nil
}

// OpenClipboard explores JSON / XML currently in the system clipboard.
func (a *App) OpenClipboard(name string) (*DocumentInfo, error) {
	text, err := a.ClipboardText()
	if err != nil {
		return nil, err
	}
	return a.OpenText(text, "", name)
}

// ClipboardText returns the clipboard content.
func (a *App) ClipboardText() (string, error) {
	text, err := wruntime.ClipboardGetText(a.ctx)
	if err != nil {
		return "", apperr.New("clipboard.read", "detail", err.Error())
	}
	return text, nil
}

// SetClipboardText puts text into the clipboard.
func (a *App) SetClipboardText(text string) error {
	if err := wruntime.ClipboardSetText(a.ctx, text); err != nil {
		return apperr.New("clipboard.write", "detail", err.Error())
	}
	return nil
}

// ---------- JSON / XML tools

// ToolValidate validates text as "json" or "xml".
func (a *App) ToolValidate(kind, text string) tools.Validation {
	if kind == "xml" {
		return tools.ValidateXML(text)
	}
	return tools.ValidateJSON(text)
}

// ToolFormat pretty-prints text ("json" / "xml") with indent "2", "4" or "tab".
func (a *App) ToolFormat(kind, text, indent string) (string, error) {
	if kind == "xml" {
		return tools.FormatXML(text, indent)
	}
	return tools.FormatJSON(text, indent)
}

// ToolMinify minifies text ("json" / "xml").
func (a *App) ToolMinify(kind, text string) (string, error) {
	if kind == "xml" {
		return tools.MinifyXML(text)
	}
	return tools.MinifyJSON(text)
}

// ---------- bcrypt

// BcryptResult is a generated hash.
type BcryptResult struct {
	Hash   string `json:"hash"`
	Cost   int    `json:"cost"`
	Millis int64  `json:"millis"`
}

// BcryptHash hashes text with cost (4–31).
func (a *App) BcryptHash(text string, cost int) (*BcryptResult, error) {
	t := time.Now()
	h, err := tools.BcryptHash(text, cost)
	if err != nil {
		return nil, err
	}
	return &BcryptResult{Hash: h, Cost: cost, Millis: time.Since(t).Milliseconds()}, nil
}

// BcryptCheck is the result of comparing text with a hash.
type BcryptCheck struct {
	Match  bool  `json:"match"`
	Cost   int   `json:"cost"`
	Millis int64 `json:"millis"`
}

// BcryptCompare checks text against a bcrypt hash.
func (a *App) BcryptCompare(hash, text string) (*BcryptCheck, error) {
	t := time.Now()
	ok, cost, err := tools.BcryptCompare(strings.TrimSpace(hash), text)
	if err != nil {
		return nil, err
	}
	return &BcryptCheck{Match: ok, Cost: cost, Millis: time.Since(t).Milliseconds()}, nil
}

// ---------- JWT

// JWTVerify verifies a token signature with a secret (HS*) or PEM public key.
func (a *App) JWTVerify(token, key string, keyBase64 bool) (*tools.JWTVerification, error) {
	return tools.VerifyJWT(token, key, keyBase64)
}
