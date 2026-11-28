package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// The backend reads the same language files as the frontend, so the native
// menu and dialogs are translated from the very first moment. This matters on
// Linux, where the menu must be built once at startup: rebuilding a GTK menu at
// runtime in Wails v2 leaves stale signal handlers and crashes on click.

//go:embed frontend/src/locales/*.json
var localeFiles embed.FS

var supportedLanguages = map[string]bool{"en": true, "pl": true}

func flattenLocale(prefix string, m map[string]any, out map[string]string) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch vv := v.(type) {
		case map[string]any:
			flattenLocale(key, vv, out)
		case string:
			out[key] = vv
		}
	}
}

// loadLocale returns flattened strings ("menu.file" → "Plik") for lang,
// with English as the fallback for missing keys.
func loadLocale(lang string) map[string]string {
	out := map[string]string{}
	for _, l := range []string{"en", lang} {
		b, err := localeFiles.ReadFile("frontend/src/locales/" + l + ".json")
		if err != nil {
			continue
		}
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			flattenLocale("", m, out)
		}
	}
	return out
}

type settings struct {
	Lang string `json:"lang"`
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Treehemoth", "settings.json")
}

func loadSettings() settings {
	var s settings
	if p := settingsPath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &s)
		}
	}
	return s
}

func saveLanguage(lang string) {
	p := settingsPath()
	if p == "" || !supportedLanguages[lang] {
		return
	}
	s := loadSettings()
	if s.Lang == lang {
		return
	}
	s.Lang = lang
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0o644)
	}
}

// detectLanguage: language chosen in the app (saved settings), otherwise the
// system locale (LC_ALL / LC_MESSAGES / LANG / LANGUAGE), otherwise English.
func detectLanguage() string {
	if l := loadSettings().Lang; supportedLanguages[l] {
		return l
	}
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		v := strings.ToLower(os.Getenv(env))
		if v == "" || v == "c" || v == "posix" {
			continue
		}
		code := v
		if i := strings.IndexAny(code, "_.@:-"); i >= 0 {
			code = code[:i]
		}
		if supportedLanguages[code] {
			return code
		}
		return "en"
	}
	return "en"
}
