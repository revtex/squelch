package admin

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestKeywordRuleRequest_CheckAllowsZeroCooldown(t *testing.T) {
	patterns, err := json.Marshal([]string{"413"})
	if err != nil {
		t.Fatal(err)
	}
	r := &keywordRuleRequest{
		Label:        "413",
		PatternsJson: string(patterns),
		CooldownSec:  0,
	}
	if err := r.check(); err != nil {
		t.Fatalf("check: %v", err)
	}
	if r.CooldownSec != 0 {
		t.Fatalf("CooldownSec = %d, want 0 (no cooldown)", r.CooldownSec)
	}
}

func TestKeywordRuleRequest_CheckRejectsNegativeCooldown(t *testing.T) {
	patterns, err := json.Marshal([]string{"413"})
	if err != nil {
		t.Fatal(err)
	}
	r := &keywordRuleRequest{
		Label:        "413",
		PatternsJson: string(patterns),
		CooldownSec:  -1,
	}
	err = r.check()
	var ue UserError
	if !errors.As(err, &ue) {
		t.Fatalf("want UserError, got %v", err)
	}
}
