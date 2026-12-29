package model

import (
	"fmt"
	"strings"
)

// UpgradePathStatus represents the status of an upgrade path
type UpgradePathStatus string

func (v UpgradePathStatus) String() string {
	return string(v)
}

const (
	InProgress UpgradePathStatus = "IN_PROGRESS"
	Scheduled  UpgradePathStatus = "SCHEDULED"
	Complete   UpgradePathStatus = "COMPLETE"
	Failed     UpgradePathStatus = "FAILED"
	Cancelled  UpgradePathStatus = "CANCELLED"
	Skipped    UpgradePathStatus = "SKIPPED"
	Verifying  UpgradePathStatus = "VERIFYING"
	// PartiallyComplete is an upgrade where some instances completed and some failed or were rolled back
	PartiallyComplete UpgradePathStatus = "PARTIALLY_COMPLETE"
)

// InstanceUpgradeStatus is the status of one instance in an upgrade path.
type InstanceUpgradeStatus string

func (v InstanceUpgradeStatus) String() string {
	return string(v)
}

const (
	InstanceUpgradePending        InstanceUpgradeStatus = "PENDING"
	InstanceUpgradeScheduled      InstanceUpgradeStatus = "SCHEDULED"
	InstanceUpgradeInProgress     InstanceUpgradeStatus = "IN_PROGRESS"
	InstanceUpgradeComplete       InstanceUpgradeStatus = "COMPLETE"
	InstanceUpgradeFailed         InstanceUpgradeStatus = "FAILED"
	InstanceUpgradeSkipped        InstanceUpgradeStatus = "SKIPPED"
	InstanceUpgradeCancelled      InstanceUpgradeStatus = "CANCELLED"
	InstanceUpgradeRollingBack    InstanceUpgradeStatus = "ROLLING_BACK"
	InstanceUpgradeRolledBack     InstanceUpgradeStatus = "ROLLED_BACK"
	InstanceUpgradeRollbackFailed InstanceUpgradeStatus = "ROLLBACK_FAILED"
)

// IsFinal reports whether the instance's upgrade has ended.
func (v InstanceUpgradeStatus) IsFinal() bool {
	switch v {
	case InstanceUpgradeComplete, InstanceUpgradeFailed, InstanceUpgradeSkipped, InstanceUpgradeCancelled,
		InstanceUpgradeRolledBack, InstanceUpgradeRollbackFailed:
		return true
	}
	return false
}

// HasStarted reports whether the instance's upgrade has started or ended, rather than waiting to start.
func (v InstanceUpgradeStatus) HasStarted() bool {
	return v != "" && v != InstanceUpgradePending && v != InstanceUpgradeScheduled
}

// UpgradeFailurePolicy says what happens to an instance whose upgrade fails.
type UpgradeFailurePolicy string

func (v UpgradeFailurePolicy) String() string {
	return string(v)
}

const (
	// ManualRollForward leaves an instance whose upgrade failed as it is. It is the default.
	ManualRollForward UpgradeFailurePolicy = "ManualRollForward"
	// AutoRollback rolls an instance whose upgrade failed back to its version before the upgrade.
	AutoRollback UpgradeFailurePolicy = "AutoRollback"
)

// ResourceConfigurationOverride is the configuration override for one resource of an instance in an upgrade.
type ResourceConfigurationOverride struct {
	CustomHelmValues map[string]interface{} `json:"customHelmValues"`
}

// InstanceConfigurationOverrides is an instance's configuration overrides in an upgrade, by resource key.
type InstanceConfigurationOverrides map[string]ResourceConfigurationOverride

// UpgradeConfigurationOverrides is an upgrade's configuration overrides, by instance ID.
type UpgradeConfigurationOverrides map[string]InstanceConfigurationOverrides

// The --upgrade-failure-policy flag values, in ctl's lowercase format. The CLI sends the API value.
const (
	ManualRollForwardFlagValue = "manual-roll-forward"
	AutoRollbackFlagValue      = "auto-rollback"
)

// UpgradeFailurePolicyFlagUsage is the help text of the --upgrade-failure-policy flag.
const UpgradeFailurePolicyFlagUsage = "What to do with an instance whose upgrade fails: " + ManualRollForwardFlagValue +
	" (default) leaves it failed, " + AutoRollbackFlagValue + " rolls it back to its previous version"

// UpgradeFailurePolicyValues are the values of the --upgrade-failure-policy flag, for shell completion.
var UpgradeFailurePolicyValues = []string{ManualRollForwardFlagValue, AutoRollbackFlagValue}

// ParseUpgradeFailurePolicy validates the --upgrade-failure-policy flag and returns the API value to send. It
// takes the flag values (manual-roll-forward, auto-rollback) and the API names (ManualRollForward,
// AutoRollback), in any case and with or without dashes or underscores. An empty value means the flag wasn't
// set, so nothing is sent and the server default applies.
func ParseUpgradeFailurePolicy(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	normalized := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(value))
	for _, policy := range []UpgradeFailurePolicy{ManualRollForward, AutoRollback} {
		if normalized == strings.ToLower(string(policy)) {
			return new(string(policy)), nil
		}
	}
	return nil, fmt.Errorf("invalid upgrade failure policy %q: must be %s or %s", value, ManualRollForwardFlagValue, AutoRollbackFlagValue)
}

type UpgradeStatus struct {
	UpgradeID      string `json:"upgrade_id"`
	Total          int64  `json:"total"`
	Pending        int64  `json:"pending"`
	InProgress     int64  `json:"in_progress"`
	Completed      int64  `json:"completed"`
	Failed         int64  `json:"failed"`
	Scheduled      *int   `json:"scheduled,omitempty"`
	Skipped        int64  `json:"skipped"`
	Status         string `json:"status"`
	NotifyCustomer bool   `json:"notify_customer"`
	// RolledBack counts the failed instances that were rolled back; they are also counted in Failed. It and
	// UpgradeFailurePolicy are always in the output, null when the server doesn't return them, because a table
	// takes its columns from the first row.
	RolledBack           *int64  `json:"failed_rolled_back"`
	UpgradeFailurePolicy *string `json:"upgrade_failure_policy"`
}

type Upgrade struct {
	UpgradeID             string  `json:"upgrade_id"`
	SourceVersion         string  `json:"source_version"`
	TargetVersion         string  `json:"target_version"`
	InstanceIDs           string  `json:"instance_ids"`
	ScheduledDate         *string `json:"scheduled_date,omitempty"`
	NotifyCustomer        bool    `json:"notify_customer"`
	MaxConcurrentUpgrades *int    `json:"max_concurrent_upgrades,omitempty"`
	UpgradeFailurePolicy  *string `json:"upgrade_failure_policy,omitempty"`
}

// UpgradePolicy is the output of upgrade change-upgrade-policy: the upgrade and its upgrade policy.
type UpgradePolicy struct {
	UpgradeID            string  `json:"upgrade_id"`
	Status               string  `json:"status"`
	SourceVersion        string  `json:"source_version"`
	TargetVersion        string  `json:"target_version"`
	ScheduledDate        *string `json:"scheduled_date"`
	UpgradeFailurePolicy *string `json:"upgrade_failure_policy"`
}

type UpgradeStatusDetail struct {
	UpgradeID            string  `json:"upgrade_id"`
	InstanceID           string  `json:"instance_id"`
	UpgradeStartTime     string  `json:"upgrade_start_time"`
	PlannedExecutionDate *string `json:"planned_execution_date"`
	UpgradeEndTime       string  `json:"upgrade_end_time"`
	UpgradeStatus        string  `json:"upgrade_status"`
	// Reason is why the instance's upgrade failed, or why the instance was rolled back or left out, if the server
	// recorded one
	Reason string `json:"reason"`
}

type UpgradeMaintenanceAction string

func (a UpgradeMaintenanceAction) String() string {
	return string(a)
}

// Maintenance actions
const (
	PauseAction          UpgradeMaintenanceAction = "pause"
	ResumeAction         UpgradeMaintenanceAction = "resume"
	CancelAction         UpgradeMaintenanceAction = "cancel"
	NotifyCustomerAction UpgradeMaintenanceAction = "notify-customer"
	SkipInstancesAction  UpgradeMaintenanceAction = "skip-instances"
)

// Maintenance event types
const (
	EventTypeScheduled = "scheduled"
	EventTypeReminder  = "reminder"
	EventTypeImmediate = "immediate"
)

// Completion status types
const (
	CompletionStatusSuccess   = "success"
	CompletionStatusCancelled = "cancelled"
	CompletionStatusSkipped   = "skipped"
)
