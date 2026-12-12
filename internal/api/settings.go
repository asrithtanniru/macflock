package api

import (
	"fmt"
	"strconv"
	"strings"
)

// Settings decide when a Mac may take work. The pool's head sets the
// defaults every Mac starts from; each Mac can override any of them for
// itself. Nothing here is fixed: it is all the owners' choice.
type Settings struct {
	IdleMinS     int     `json:"idle_min_s"`     // no keyboard or mouse input for this long first (0: work any time)
	RequireAC    bool    `json:"require_ac"`     // only while on the charger
	BatteryFloor int     `json:"battery_floor"`  // on battery, stand by below this percent
	MinFreeGB    float64 `json:"min_free_gb"`    // leave at least this much memory for the owner
	PauseWhenHot bool    `json:"pause_when_hot"` // stand by while macOS throttles the CPU for heat
}

// DefaultSettings is what a pool starts with until its head changes it.
func DefaultSettings() Settings {
	return Settings{IdleMinS: 180, RequireAC: true, BatteryFloor: 50, MinFreeGB: 6, PauseWhenHot: true}
}

func (s Settings) Validate() error {
	switch {
	case s.IdleMinS < 0 || s.IdleMinS > 24*3600:
		return fmt.Errorf("idle time must be between 0 and 1440 minutes")
	case s.BatteryFloor < 0 || s.BatteryFloor > 100:
		return fmt.Errorf("battery floor must be between 0 and 100%%")
	case s.MinFreeGB < 0 || s.MinFreeGB > 1024:
		return fmt.Errorf("free memory must be between 0 and 1024 GB")
	}
	return nil
}

// Overrides are one Mac's own choices. A nil field follows the pool.
type Overrides struct {
	IdleMinS     *int     `json:"idle_min_s,omitempty"`
	RequireAC    *bool    `json:"require_ac,omitempty"`
	BatteryFloor *int     `json:"battery_floor,omitempty"`
	MinFreeGB    *float64 `json:"min_free_gb,omitempty"`
	PauseWhenHot *bool    `json:"pause_when_hot,omitempty"`
}

// Apply returns s with this Mac's overrides on top.
func (o Overrides) Apply(s Settings) Settings {
	if o.IdleMinS != nil {
		s.IdleMinS = *o.IdleMinS
	}
	if o.RequireAC != nil {
		s.RequireAC = *o.RequireAC
	}
	if o.BatteryFloor != nil {
		s.BatteryFloor = *o.BatteryFloor
	}
	if o.MinFreeGB != nil {
		s.MinFreeGB = *o.MinFreeGB
	}
	if o.PauseWhenHot != nil {
		s.PauseWhenHot = *o.PauseWhenHot
	}
	return s
}

// SettingKeys are the names people type: macflock config set <key> <value>.
var SettingKeys = []string{"idle-minutes", "charger-only", "battery-floor", "min-free-gb", "pause-when-hot"}

// Get formats one setting for people.
func (s Settings) Get(key string) string {
	switch key {
	case "idle-minutes":
		return strconv.FormatFloat(float64(s.IdleMinS)/60, 'f', -1, 64)
	case "charger-only":
		return onOff(s.RequireAC)
	case "battery-floor":
		return strconv.Itoa(s.BatteryFloor)
	case "min-free-gb":
		return strconv.FormatFloat(s.MinFreeGB, 'f', -1, 64)
	case "pause-when-hot":
		return onOff(s.PauseWhenHot)
	}
	return ""
}

// Set parses a value typed by a person into s.
func (s *Settings) Set(key, value string) error {
	o := Overrides{}
	if err := o.Set(key, value); err != nil {
		return err
	}
	next := o.Apply(*s)
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

// Set records this Mac's own value for key.
func (o *Overrides) Set(key, value string) error {
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "%"))
	switch key {
	case "idle-minutes":
		m, err := strconv.ParseFloat(value, 64)
		if err != nil || m < 0 || m > 1440 {
			return fmt.Errorf("idle-minutes takes minutes from 0 to 1440, e.g. 3")
		}
		v := int(m * 60)
		o.IdleMinS = &v
	case "charger-only", "pause-when-hot":
		b, err := parseOnOff(value)
		if err != nil {
			return fmt.Errorf("%s takes on or off", key)
		}
		if key == "charger-only" {
			o.RequireAC = &b
		} else {
			o.PauseWhenHot = &b
		}
	case "battery-floor":
		v, err := strconv.Atoi(value)
		if err != nil || v < 0 || v > 100 {
			return fmt.Errorf("battery-floor takes a percent from 0 to 100, e.g. 30")
		}
		o.BatteryFloor = &v
	case "min-free-gb":
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || v < 0 || v > 1024 {
			return fmt.Errorf("min-free-gb takes gigabytes, e.g. 4")
		}
		o.MinFreeGB = &v
	default:
		return fmt.Errorf("unknown setting %q (settings: %s)", key, strings.Join(SettingKeys, ", "))
	}
	return nil
}

// Unset makes this Mac follow the pool again for key ("all" for every key).
func (o *Overrides) Unset(key string) error {
	switch key {
	case "all":
		*o = Overrides{}
	case "idle-minutes":
		o.IdleMinS = nil
	case "charger-only":
		o.RequireAC = nil
	case "battery-floor":
		o.BatteryFloor = nil
	case "min-free-gb":
		o.MinFreeGB = nil
	case "pause-when-hot":
		o.PauseWhenHot = nil
	default:
		return fmt.Errorf("unknown setting %q (settings: %s)", key, strings.Join(SettingKeys, ", "))
	}
	return nil
}

// Has reports whether this Mac overrides key.
func (o Overrides) Has(key string) bool {
	switch key {
	case "idle-minutes":
		return o.IdleMinS != nil
	case "charger-only":
		return o.RequireAC != nil
	case "battery-floor":
		return o.BatteryFloor != nil
	case "min-free-gb":
		return o.MinFreeGB != nil
	case "pause-when-hot":
		return o.PauseWhenHot != nil
	}
	return false
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func parseOnOff(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("not on/off")
}
