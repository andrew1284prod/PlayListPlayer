package main

import (
	"embed"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

//go:embed languages/*.lang
var builtinLangFS embed.FS

type langDef struct {
	Code string
	Name string
}

type langStore struct {
	mu    sync.RWMutex
	order []langDef
	texts map[string]map[string]string
}

var languages = &langStore{texts: map[string]map[string]string{}}
var langOnce sync.Once

func ensureLanguages() {
	langOnce.Do(reloadLanguages)
}

func languagesDir() string {
	return filepath.Join(filepath.Dir(configPath()), "languages")
}

func parseLangFile(raw []byte, fallbackCode string) (langDef, map[string]string) {
	def := langDef{Code: fallbackCode, Name: fallbackCode}
	texts := map[string]string{}
	s := strings.TrimPrefix(string(raw), "\uFEFF")
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "" {
			continue
		}
		switch key {
		case "language_code":
			if val != "" {
				def.Code = val
			}
		case "language_name":
			if val != "" {
				def.Name = val
			}
		default:
			texts[key] = strings.ReplaceAll(val, `\n`, "\n")
		}
	}
	return def, texts
}

const langReadme = `PlaylistPlayer language packs

Put custom .lang files into this folder. Copy english.lang.template or
russian.lang.template to <name>.lang, translate values and set
language_code and language_name. Files are reloaded when Settings opens;
custom languages appear in the language list.

Built-in English (en) and Russian (ru) codes cannot be overridden.
Use a new language_code for community translations. Missing keys fall
back to English, then to the key name.
`

func ensureLanguagesDir() {
	dir := languagesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	writeTemplate := func(src, dst string) {
		path := filepath.Join(dir, dst)
		if _, err := os.Stat(path); err == nil {
			return
		}
		raw, err := builtinLangFS.ReadFile("languages/" + src)
		if err != nil {
			return
		}
		header := "# Copy to <name>.lang, set language_code/language_name and translate values.\n"
		_ = os.WriteFile(path, append([]byte(header), raw...), 0o644)
	}
	writeTemplate("english.lang", "english.lang.template")
	writeTemplate("russian.lang", "russian.lang.template")
	readme := filepath.Join(dir, "README.txt")
	if _, err := os.Stat(readme); os.IsNotExist(err) {
		_ = os.WriteFile(readme, []byte(langReadme), 0o644)
	}
}

func reloadLanguages() {
	ensureLanguagesDir()
	order := []langDef{}
	texts := map[string]map[string]string{}
	add := func(def langDef, m map[string]string) {
		if _, exists := texts[def.Code]; exists {
			return
		}
		order = append(order, def)
		texts[def.Code] = m
	}
	for _, name := range []string{"english.lang", "russian.lang"} {
		raw, err := builtinLangFS.ReadFile("languages/" + name)
		if err != nil {
			continue
		}
		def, m := parseLangFile(raw, strings.TrimSuffix(name, ".lang"))
		add(def, m)
	}
	if ents, err := os.ReadDir(languagesDir()); err == nil {
		names := make([]string, 0, len(ents))
		for _, ent := range ents {
			if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".lang") {
				continue
			}
			names = append(names, ent.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			raw, err := os.ReadFile(filepath.Join(languagesDir(), name))
			if err != nil {
				continue
			}
			def, m := parseLangFile(raw, strings.TrimSuffix(name, ".lang"))
			if def.Code == "" {
				def.Code = strings.TrimSuffix(name, ".lang")
			}
			if def.Name == "" {
				def.Name = def.Code
			}
			add(def, m)
		}
	}
	languages.mu.Lock()
	languages.order = order
	languages.texts = texts
	languages.mu.Unlock()
}

func languageExists(code string) bool {
	ensureLanguages()
	languages.mu.RLock()
	defer languages.mu.RUnlock()
	_, ok := languages.texts[code]
	return ok
}

func availableLanguages() []langDef {
	ensureLanguages()
	languages.mu.RLock()
	defer languages.mu.RUnlock()
	out := make([]langDef, len(languages.order))
	copy(out, languages.order)
	return out
}

func languageName(code string) string {
	ensureLanguages()
	languages.mu.RLock()
	defer languages.mu.RUnlock()
	for _, def := range languages.order {
		if def.Code == code {
			return def.Name
		}
	}
	return code
}

func tr(lang, key string) string {
	ensureLanguages()
	languages.mu.RLock()
	defer languages.mu.RUnlock()
	if m, ok := languages.texts[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if m, ok := languages.texts["en"]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}
