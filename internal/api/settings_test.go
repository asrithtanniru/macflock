package api

import (
	"encoding/json"
	"testing"
)

func TestOverridesFollowPoolUntilSet(t *testing.T) {
	pool := DefaultSettings()
	pool.BatteryFloor = 40
	var o Overrides
	if got := o.Apply(pool); got != pool {
		t.Fatalf("no overrides should mean pool settings, got %+v", got)
	}
	if err := o.Set("battery-floor", "20%"); err != nil {
		t.Fatal(err)
	}
	if err := o.Set("idle-minutes", "0"); err != nil {
		t.Fatal(err)
	}
	if err := o.Set("charger-only", "off"); err != nil {
		t.Fatal(err)
	}
	got := o.Apply(pool)
	if got.BatteryFloor != 20 || got.IdleMinS != 0 || got.RequireAC {
		t.Fatalf("overrides not applied: %+v", got)
	}
	if got.MinFreeGB != pool.MinFreeGB || !got.PauseWhenHot {
		t.Fatalf("untouched settings should follow the pool: %+v", got)
	}
	o.Unset("battery-floor")
	if o.Apply(pool).BatteryFloor != 40 {
		t.Fatal("unset should fall back to the pool")
	}
	o.Unset("all")
	if o != (Overrides{}) {
		t.Fatal("unset all should clear everything")
	}
}

func TestSettingsRejectBadValues(t *testing.T) {
	s := DefaultSettings()
	for _, kv := range [][2]string{{"battery-floor", "150"}, {"idle-minutes", "-1"}, {"charger-only", "maybe"}, {"nope", "1"}, {"min-free-gb", "x"}} {
		if err := s.Set(kv[0], kv[1]); err == nil {
			t.Errorf("%s=%s should be rejected", kv[0], kv[1])
		}
	}
	if s != DefaultSettings() {
		t.Fatal("a rejected value must not change settings")
	}
	if err := s.Set("idle-minutes", "2.5"); err != nil || s.IdleMinS != 150 || s.Get("idle-minutes") != "2.5" {
		t.Fatalf("idle-minutes 2.5 -> %d s (%v)", s.IdleMinS, err)
	}
}

// Configs written by 0.2 stored a full gate; they must load as overrides.
func TestOldConfigGateLoadsAsOverrides(t *testing.T) {
	var o Overrides
	if err := json.Unmarshal([]byte(`{"idle_min_s":0,"require_ac":false,"battery_floor":20,"min_free_gb":3}`), &o); err != nil {
		t.Fatal(err)
	}
	got := o.Apply(DefaultSettings())
	want := Settings{IdleMinS: 0, RequireAC: false, BatteryFloor: 20, MinFreeGB: 3, PauseWhenHot: true}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}
