package main

import (
	"fmt"
	"os"
	"strings"
)

const (
	LocaleZhCN       = "zh-CN"
	LocaleEn         = "en"
	localeStorageKey = "locale"
)

func normalizeLocale(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	if strings.HasPrefix(s, "en") {
		return LocaleEn
	}
	if strings.HasPrefix(s, "zh") {
		return LocaleZhCN
	}
	return LocaleZhCN
}

func detectSystemLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "en") {
				return LocaleEn
			}
			if strings.HasPrefix(strings.ToLower(v), "zh") {
				return LocaleZhCN
			}
		}
	}
	return LocaleZhCN
}

func lookupText(loc, key string) string {
	switch normalizeLocale(loc) {
	case LocaleEn:
		if v, ok := catalogEn[key]; ok {
			return v
		}
	default:
		if v, ok := catalogZhCN[key]; ok {
			return v
		}
	}
	if v, ok := catalogZhCN[key]; ok {
		return v
	}
	if v, ok := catalogEn[key]; ok {
		return v
	}
	return key
}

func (s *appState) tr(key string) string {
	return lookupText(s.uiLocale.Get(), key)
}

func (s *appState) trf(key string, args ...any) string {
	return fmt.Sprintf(lookupText(s.uiLocale.Get(), key), args...)
}

func translatePhrase(loc, zh string) string {
	if normalizeLocale(loc) == LocaleEn {
		if en, ok := phraseEn[zh]; ok {
			return en
		}
	}
	return zh
}

func (s *appState) t(zh string) string {
	return translatePhrase(s.uiLocale.Get(), zh)
}

func (s *appState) tf(zhFmt string, args ...any) string {
	return fmt.Sprintf(translatePhrase(s.uiLocale.Get(), zhFmt), args...)
}

func (s *appState) setLocale(loc string) {
	norm := normalizeLocale(loc)
	s.uiLocale.Set(norm)
	s.cx.Storage().SetItem(localeStorageKey, norm)
}
