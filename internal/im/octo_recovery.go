package im

import (
	"fmt"
	"math"
	"time"
)

// Built-in Octo kick-recovery defaults and the allowed interval range, in seconds.
const (
	DefaultOctoAutoRecoverOnKick   = true
	DefaultOctoKickRecoverInterval = 15
	MinOctoKickRecoverInterval     = 5
	MaxOctoKickRecoverInterval     = 300
)

// OctoRecoveryPolicy controls how an Octo WebSocket channel responds when the
// server disconnects it with ReasonConnectKick (12).
type OctoRecoveryPolicy struct {
	AutoRecoverOnKick   bool
	KickRecoverInterval time.Duration
}

// DefaultOctoRecoveryPolicy returns the built-in Octo kick-recovery policy used
// when a channel has no saved recovery settings.
func DefaultOctoRecoveryPolicy() OctoRecoveryPolicy {
	return OctoRecoveryPolicy{
		AutoRecoverOnKick:   DefaultOctoAutoRecoverOnKick,
		KickRecoverInterval: DefaultOctoKickRecoverInterval * time.Second,
	}
}

// ReadOctoRecoveryPolicy parses and validates Octo kick-recovery settings from
// channel credentials JSON. Missing fields fall back to production defaults
// (auto-recover enabled, 15-second interval).
func ReadOctoRecoveryPolicy(config map[string]interface{}) (OctoRecoveryPolicy, error) {
	policy := DefaultOctoRecoveryPolicy()
	if config == nil {
		return policy, nil
	}
	if raw, exists := config["auto_recover_on_kick"]; exists {
		val, ok := raw.(bool)
		if !ok {
			return policy, fmt.Errorf("invalid Octo boolean setting auto_recover_on_kick")
		}
		policy.AutoRecoverOnKick = val
	}
	if raw, exists := config["kick_recover_interval_sec"]; exists {
		var secs int
		switch v := raw.(type) {
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
				return policy, fmt.Errorf("invalid Octo kick_recover_interval_sec")
			}
			secs = int(v)
		case int:
			secs = v
		case int64:
			secs = int(v)
		default:
			return policy, fmt.Errorf("invalid Octo kick_recover_interval_sec")
		}
		if secs < MinOctoKickRecoverInterval || secs > MaxOctoKickRecoverInterval {
			return policy, fmt.Errorf(
				"invalid Octo kick_recover_interval_sec: must be between %d and %d",
				MinOctoKickRecoverInterval,
				MaxOctoKickRecoverInterval,
			)
		}
		policy.KickRecoverInterval = time.Duration(secs) * time.Second
	}
	return policy, nil
}
