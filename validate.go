package acp

import (
	"encoding/json"
	"fmt"
)

// The validate methods hold what the spec makes an agent reject with invalid
// params before it looks at its own state; bind calls them.

func (r NewSessionRequest) validate() error    { return validateInitial(r.ConfigOptions) }
func (r LoadSessionRequest) validate() error   { return validateInitial(r.ConfigOptions) }
func (r ResumeSessionRequest) validate() error { return validateInitial(r.ConfigOptions) }

func (r SetSessionConfigOptionRequest) validate() error {
	return validateConfigValue(r.ConfigID, r.Type, r.Value)
}

func validateInitial(options []InitialSessionConfigOption) error {
	seen := map[SessionConfigID]bool{}
	for _, o := range options {
		if o.ConfigID == "" {
			return fmt.Errorf("configOptions entry without a configId")
		}
		if seen[o.ConfigID] {
			return fmt.Errorf("configOptions sets %q twice", o.ConfigID)
		}
		seen[o.ConfigID] = true
		if err := validateConfigValue(o.ConfigID, o.Type, o.Value); err != nil {
			return err
		}
	}
	return nil
}

// validateConfigValue checks that value is a boolean for type "boolean" and a
// value ID, a string, for any other type.
func validateConfigValue(id SessionConfigID, typ string, value json.RawMessage) error {
	var v any
	_ = json.Unmarshal(value, &v) // a missing value fails the checks below
	if _, isBool := v.(bool); typ == "boolean" && !isBool {
		return fmt.Errorf("config option %q needs a boolean value", id)
	}
	if _, isString := v.(string); typ != "boolean" && !isString {
		return fmt.Errorf("config option %q needs a string value", id)
	}
	return nil
}
