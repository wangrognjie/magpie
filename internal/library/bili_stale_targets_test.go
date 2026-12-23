package library

import (
	"slices"
	"testing"
)

// TestBiliStaleTargetsDroppedOnSwitchOn (#11221): targets left from a
// provider since switched off, a model no longer picked, or a recipe the
// file lost are reported on read and dropped when the summary is
// switched on, with magpie's own model entries for them. Switching off
// drops nothing, so the picked models survive an off/on cycle.
func TestBiliStaleTargetsDroppedOnSwitchOn(t *testing.T) {
	h, _ := biliSandbox(t, "4567")
	write(t, biliCfgPath(h), `{
  "providers": {
    "magpie": { "baseUrl": "http://127.0.0.1:4567/v1", "api": "openai", "credentialRef": "magpie",
      "models": { "kept/model": {}, "off/model": {}, "unpicked/model": {} } },
    "claude": { "baseUrl": "https://api.anthropic.com/v1", "api": "anthropic", "models": { "claude-haiku": {} } }
  },
  "compress": { "externalSummary": { "enabled": false,
    "targets": ["magpie/off/model", "magpie/kept/model", "magpie/unpicked/model", "gone/model", "claude/claude-haiku"] } }
}`)
	was := biliServedModels
	biliServedModels = func() map[string]bool { return map[string]bool{"kept/model": true} }
	t.Cleanup(func() { biliServedModels = was })

	s := biliMust[*BiliSettings](t)(ReadBiliSettings())
	if want := []string{"magpie/off/model", "magpie/unpicked/model", "gone/model"}; !slices.Equal(s.StaleTargets, want) {
		t.Fatalf("stale on read: %v, want %v", s.StaleTargets, want)
	}
	// switching off (already off) keeps every target
	off := false
	s = biliMust[*BiliSettings](t)(SetBiliSettings(BiliChange{Summary: &off}))
	if len(s.Targets) != 5 || len(s.DroppedTargets) != 0 {
		t.Fatalf("switching off dropped targets: %v %v", s.Targets, s.DroppedTargets)
	}
	// switching on drops the stale ones and says which
	on := true
	s = biliMust[*BiliSettings](t)(SetBiliSettings(BiliChange{Summary: &on}))
	if want := []string{"magpie/kept/model", "claude/claude-haiku"}; !slices.Equal(s.Targets, want) {
		t.Fatalf("targets after switch on: %v, want %v", s.Targets, want)
	}
	if want := []string{"magpie/off/model", "magpie/unpicked/model", "gone/model"}; !slices.Equal(s.DroppedTargets, want) {
		t.Fatalf("dropped: %v, want %v", s.DroppedTargets, want)
	}
	if len(s.StaleTargets) != 0 {
		t.Fatalf("still stale: %v", s.StaleTargets)
	}
	r := biliJSON(t, biliCfgPath(h))
	if r.Get(`providers.magpie.models.off\/model`).Exists() || r.Get(`providers.magpie.models.unpicked\/model`).Exists() {
		t.Errorf("magpie's model entries for dropped targets kept: %s", r.Get("providers.magpie.models").Raw)
	}
	if !r.Get(`providers.magpie.models.kept\/model`).Exists() {
		t.Errorf("kept model's entry dropped: %s", r.Get("providers.magpie.models").Raw)
	}
	// all stale: switching on refuses rather than enabling an empty pool
	write(t, biliCfgPath(h), `{"providers":{"magpie":{"baseUrl":"http://127.0.0.1:4567/v1","api":"openai","credentialRef":"magpie","models":{"off/model":{}}}},
		"compress":{"externalSummary":{"enabled":false,"targets":["magpie/off/model"]}}}`)
	if _, err := SetBiliSettings(BiliChange{Summary: &on}); err == nil {
		t.Error("summary switched on with only stale targets")
	}
}
