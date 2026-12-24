package main

import (
	"regexp"
	"sort"
	"testing"
)

var fmtVerbRe = regexp.MustCompile(`%[-+#0]*\d*(?:\.\d+)?[vTtbcdoqxXUeEfFgGsp%]`)

func extractVerbs(s string) []string {
	matches := fmtVerbRe.FindAllString(s, -1)
	sort.Strings(matches)
	return matches
}

func TestI18nCatalogParity(t *testing.T) {
	for k, zh := range catalogZhCN {
		if zh == "" {
			t.Errorf("zh-CN value empty for key %q", k)
		}
		en, ok := catalogEn[k]
		if !ok {
			t.Errorf("missing en translation for key %q", k)
			continue
		}
		if en == "" {
			t.Errorf("en value empty for key %q", k)
		}
		zv := extractVerbs(zh)
		ev := extractVerbs(en)
		if len(zv) != len(ev) {
			t.Errorf("format verb count mismatch for %q: zh=%v en=%v", k, zv, ev)
			continue
		}
		for i := range zv {
			if zv[i] != ev[i] {
				t.Errorf("format verb mismatch for %q: zh=%v en=%v", k, zv, ev)
				break
			}
		}
	}
	for k := range catalogEn {
		if _, ok := catalogZhCN[k]; !ok {
			t.Errorf("extra en key without zh-CN translation: %q", k)
		}
	}
}

func TestI18nNormalizeAndFallback(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"", LocaleZhCN},
		{"zh", LocaleZhCN},
		{"zh_CN.UTF-8", LocaleZhCN},
		{"zh-Hans", LocaleZhCN},
		{"en", LocaleEn},
		{"en_US.UTF-8", LocaleEn},
		{"EN-GB", LocaleEn},
		{"fr-FR", LocaleZhCN},
	}
	for _, tc := range cases {
		if got := normalizeLocale(tc.raw); got != tc.want {
			t.Errorf("normalizeLocale(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	if got := lookupText(LocaleEn, "nav.settings"); got != "Settings" {
		t.Errorf("lookupText(en, nav.settings) = %q, want Settings", got)
	}
	if got := lookupText(LocaleZhCN, "nav.settings"); got != "设置" {
		t.Errorf("lookupText(zh-CN, nav.settings) = %q, want 设置", got)
	}
	if got := lookupText(LocaleEn, "nonexistent.key"); got != "nonexistent.key" {
		t.Errorf("fallback for missing key = %q, want nonexistent.key", got)
	}
}

func TestI18nPhraseParity(t *testing.T) {
	for zh, en := range phraseEn {
		if zh == "" {
			t.Errorf("empty zh key in phraseEn")
		}
		if en == "" {
			t.Errorf("empty en translation for phrase %q", zh)
			continue
		}
		zv := extractVerbs(zh)
		ev := extractVerbs(en)
		if len(zv) != len(ev) {
			t.Errorf("phrase verb count mismatch for %q: zh=%v en=%v", zh, zv, ev)
			continue
		}
		for i := range zv {
			if zv[i] != ev[i] {
				t.Errorf("phrase verb mismatch for %q: zh=%v en=%v", zh, zv, ev)
				break
			}
		}
	}
}
