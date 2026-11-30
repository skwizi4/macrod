package main

import (
	"slices"
	"testing"

	"macro-collector/internal/config"
	"macro-collector/internal/sources/fred"
)

// requiredKeys follows the config: FRED with FRED series, Gemini, the
// deploy keys of git and the site, the bot pair, the webhook URL.
func TestRequiredKeys(t *testing.T) {
	cfg := configs(t)["config.example.yaml"]
	base := requiredKeys(cfg)
	if !slices.Contains(base, fred.EnvAPIKey) {
		t.Errorf("example without %s: %v", fred.EnvAPIKey, base)
	}
	c := *cfg
	c.FRED.Series = nil
	c.Classify.Gemini.Enabled = false
	c.Git.Enabled, c.Site.Enabled, c.Notify.TelegramBot, c.Webhook.Enabled = false, false, false, false
	if got := requiredKeys(&c); len(got) != 0 {
		t.Errorf("nothing enabled: %v", got)
	}
	c.Classify.Gemini.Enabled = true
	c.Git.Enabled, c.Site.Enabled, c.Notify.TelegramBot, c.Webhook.Enabled = true, true, true, true
	want := []string{config.EnvGeminiKey, config.EnvGitSSHKey, config.EnvSiteSSHKey, config.EnvTGBotToken, config.EnvTGChatID, config.EnvWebhookURL}
	if got := requiredKeys(&c); !slices.Equal(got, want) {
		t.Errorf("all enabled: %v, want %v", got, want)
	}
	// Every shipped config asks for FRED: they all have FRED series.
	for name, cfg := range configs(t) {
		if !slices.Contains(requiredKeys(cfg), fred.EnvAPIKey) {
			t.Errorf("%s: no %s", name, fred.EnvAPIKey)
		}
	}
}

// The numeric --source values are all sections in config order, enabled
// or not (a disabled one is a known name that fails with "not enabled").
func TestNumericSourceNames(t *testing.T) {
	cfg := configs(t)["presets/rates-only.yaml"]
	got := numericSourceNames(cfg)
	if !slices.Equal(got, allNumericSources()) || got[0] != config.SourceECB || got[len(got)-1] != config.SourceAAII {
		t.Errorf("names %v", got)
	}
	for _, n := range got {
		if !isNumericSource(cfg, n) {
			t.Errorf("%s not numeric", n)
		}
	}
	if isNumericSource(cfg, "fred") || isNumericSource(cfg, "") {
		t.Error("fred or empty taken as numeric")
	}
}
