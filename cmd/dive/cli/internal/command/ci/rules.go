package ci

import (
	"errors"
	"fmt"
	"github.com/dustin/go-humanize"
	"math"
	"strconv"
	"strings"
)

const (
	ciKeyLowestEfficiencyThreshold = "lowestEfficiency"
	ciKeyHighestWastedBytes        = "highestWastedBytes"
	ciKeyHighestUserWastedPercent  = "highestUserWastedPercent"
	ciKeyMaxLayerCount             = "maxLayerCount"
)

func Rules(lowerEfficiency, highestWastedBytes, highestUserWastedPercent, maxLayerCount string) ([]Rule, error) {
	var rules []Rule
	var errs []error

	lowestEfficiencyRule, err := NewLowestEfficiencyRule(lowerEfficiency)
	if err != nil {
		errs = append(errs, err)
	}
	rules = append(rules, lowestEfficiencyRule)

	highestWastedBytesRule, err := NewHighestWastedBytesRule(highestWastedBytes)
	if err != nil {
		errs = append(errs, err)
	}
	rules = append(rules, highestWastedBytesRule)

	highestUserWastedPercentRule, err := NewHighestUserWastedPercentRule(highestUserWastedPercent)
	if err != nil {
		errs = append(errs, err)
	}
	rules = append(rules, highestUserWastedPercentRule)

	maxLayerCountRule, err := NewMaxLayerCountRule(maxLayerCount)
	if err != nil {
		errs = append(errs, err)
	}
	rules = append(rules, maxLayerCountRule)

	return rules, errors.Join(errs...)

}

func DisabledRule(key string) Rule {
	return &BaseRule{
		key:         key,
		configValue: "disabled",
		evaluator: func(_ Stats) (RuleStatus, string) {
			return RuleDisabled, "rule disabled"
		},
	}
}

type BaseRule struct {
	key         string
	configValue string
	status      RuleStatus
	evaluator   func(Stats) (RuleStatus, string)
}

func (rule *BaseRule) Key() string {
	return rule.key
}

func (rule *BaseRule) Configuration() string {
	return rule.configValue
}

func (rule *BaseRule) Evaluate(result Stats) (RuleStatus, string) {
	if rule.status != RuleUnknown {
		return rule.status, ""
	}
	return rule.evaluator(result)
}

// LowestEfficiencyRule checks if image efficiency is above threshold
type LowestEfficiencyRule struct {
	BaseRule
	threshold float64
}

// HighestWastedBytesRule checks if wasted bytes are below threshold
type HighestWastedBytesRule struct {
	BaseRule
	threshold uint64
}

// HighestUserWastedPercentRule checks if percentage of wasted bytes is below threshold
type HighestUserWastedPercentRule struct {
	BaseRule
	threshold float64
}

// MaxLayerCountRule checks if the number of layers with data is at most threshold
type MaxLayerCountRule struct {
	BaseRule
	threshold int
}

func NewLowestEfficiencyRule(configValue string) (Rule, error) {
	if isRuleDisabled(configValue) {
		return DisabledRule(ciKeyLowestEfficiencyThreshold), nil
	}

	threshold, err := strconv.ParseFloat(configValue, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid %s config value, given %q: %v",
			ciKeyLowestEfficiencyThreshold, configValue, err)
	}

	// NaN fails every comparison, so it would never trip the rule
	if math.IsNaN(threshold) || threshold < 0 || threshold > 1 {
		return nil, fmt.Errorf("%s config value is outside allowed range (0-1), given '%f'",
			ciKeyLowestEfficiencyThreshold, threshold)
	}

	return &LowestEfficiencyRule{
		BaseRule: BaseRule{
			key:         ciKeyLowestEfficiencyThreshold,
			configValue: configValue,
		},
		threshold: threshold,
	}, nil
}

func (r *LowestEfficiencyRule) Evaluate(analysis Stats) (RuleStatus, string) {
	if r.threshold > analysis.Efficiency {
		return RuleFailed, fmt.Sprintf(
			"image efficiency is too low (efficiency=%s < threshold=%v)",
			formatAgainst(analysis.Efficiency, func(v float64) bool { return v < r.threshold }), r.threshold)
	}
	return RulePassed, ""
}

// NewHighestWastedBytesRule creates a new rule to check wasted bytes
func NewHighestWastedBytesRule(configValue string) (Rule, error) {
	if isRuleDisabled(configValue) {
		return DisabledRule(ciKeyHighestWastedBytes), nil
	}

	threshold, err := humanize.ParseBytes(configValue)
	if err != nil {
		return nil, fmt.Errorf("invalid highestWastedBytes config value, given %q: %v",
			configValue, err)
	}

	return &HighestWastedBytesRule{
		BaseRule: BaseRule{
			key:         ciKeyHighestWastedBytes,
			configValue: configValue,
		},
		threshold: threshold,
	}, nil
}

func (r *HighestWastedBytesRule) Evaluate(analysis Stats) (RuleStatus, string) {
	if analysis.WastedBytes > r.threshold {
		return RuleFailed, fmt.Sprintf(
			"too many bytes wasted (wasted-bytes=%d > threshold=%v)",
			analysis.WastedBytes, r.threshold)
	}
	return RulePassed, ""
}

// NewHighestUserWastedPercentRule creates a new rule to check percentage of wasted bytes
func NewHighestUserWastedPercentRule(configValue string) (Rule, error) {
	if isRuleDisabled(configValue) {
		return DisabledRule(ciKeyHighestUserWastedPercent), nil
	}

	threshold, err := strconv.ParseFloat(configValue, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid highestUserWastedPercent config value, given %q: %v",
			configValue, err)
	}

	if math.IsNaN(threshold) || threshold < 0 || threshold > 1 {
		return nil, fmt.Errorf("highestUserWastedPercent config value is outside allowed range (0-1), given '%f'",
			threshold)
	}

	return &HighestUserWastedPercentRule{
		BaseRule: BaseRule{
			key:         ciKeyHighestUserWastedPercent,
			configValue: configValue,
		},
		threshold: threshold,
	}, nil
}

func (r *HighestUserWastedPercentRule) Evaluate(analysis Stats) (RuleStatus, string) {
	if analysis.WastedUserPercent > r.threshold {
		return RuleFailed, fmt.Sprintf(
			"too many bytes wasted, relative to the user bytes added (%%-user-wasted-bytes=%s > threshold=%v)",
			formatAgainst(analysis.WastedUserPercent, func(v float64) bool { return v > r.threshold }), r.threshold)
	}
	return RulePassed, ""
}

// NewMaxLayerCountRule creates a new rule to check the number of layers with data
func NewMaxLayerCountRule(configValue string) (Rule, error) {
	if isRuleDisabled(configValue) {
		return DisabledRule(ciKeyMaxLayerCount), nil
	}

	threshold, err := strconv.Atoi(configValue)
	if err != nil {
		return nil, fmt.Errorf("invalid %s config value, given %q: %v",
			ciKeyMaxLayerCount, configValue, err)
	}

	if threshold < 0 {
		return nil, fmt.Errorf("%s config value must be a non-negative integer, given '%d'",
			ciKeyMaxLayerCount, threshold)
	}

	return &MaxLayerCountRule{
		BaseRule: BaseRule{
			key:         ciKeyMaxLayerCount,
			configValue: configValue,
		},
		threshold: threshold,
	}, nil
}

func (r *MaxLayerCountRule) Evaluate(analysis Stats) (RuleStatus, string) {
	if analysis.LayerCount > r.threshold {
		return RuleFailed, fmt.Sprintf(
			"too many layers (layer-count=%d > threshold=%d)",
			analysis.LayerCount, r.threshold)
	}
	return RulePassed, ""
}

// formatAgainst prints v with two decimals, or with as many more as it takes for the printed value to still fail the
// rule. Otherwise 0.8996 against a 0.9 threshold reads as "efficiency=0.90 < threshold=0.9"
func formatAgainst(v float64, fails func(float64) bool) string {
	for prec := 2; prec <= 16; prec++ {
		s := strconv.FormatFloat(v, 'f', prec, 64)
		if p, err := strconv.ParseFloat(s, 64); err == nil && fails(p) {
			return s
		}
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func isRuleDisabled(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	return value == "" || value == "disabled" || value == "off" || value == "false"
}
