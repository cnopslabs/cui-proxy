package config

import "testing"

func TestCUIRuleValidation(t *testing.T) {
	rule := Rule{Name: "suspected", Type: "cui"}
	cfg := base()
	cfg.Rules = []Rule{rule}
	if err := cfg.Validate(); err != nil {
		t.Fatal("valid CUI rule was rejected")
	}
	if EffectiveAction(ProfileSanitize, rule) != ActionBlock {
		t.Fatal("suspected CUI must block under the sanitize profile")
	}
	cfg.Rules[0].Action = ActionSanitize
	if err := cfg.Validate(); err == nil {
		t.Fatal("CUI rule cannot redact a document based on its indicators")
	}
	cfg.Rules[0] = rule
	cfg.Policy.OnError = "passthrough"
	if err := cfg.Validate(); err == nil {
		t.Fatal("passthrough could forward unchecked suspected CUI")
	}
}
