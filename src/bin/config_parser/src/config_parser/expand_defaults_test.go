package config_parser

import (
	"config"
	"fmt"
	"testing"
)

var expandDefaultsTest = []struct {
	ty     config.ReportDefinition_ReportType
	policy config.SystemProfileSelectionPolicy
}{
	{ty: config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},
	{ty: config.ReportDefinition_FLEETWIDE_HISTOGRAMS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},
	{ty: config.ReportDefinition_FLEETWIDE_MEANS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},
	{ty: config.ReportDefinition_UNIQUE_DEVICE_NUMERIC_STATS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},
	{ty: config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},
	{ty: config.ReportDefinition_STRING_COUNTS, policy: config.SystemProfileSelectionPolicy_REPORT_ALL},

	{ty: config.ReportDefinition_UNIQUE_DEVICE_COUNTS, policy: config.SystemProfileSelectionPolicy_SELECT_DEFAULT},
	{ty: config.ReportDefinition_UNIQUE_DEVICE_HISTOGRAMS, policy: config.SystemProfileSelectionPolicy_SELECT_DEFAULT},
	{ty: config.ReportDefinition_HOURLY_VALUE_HISTOGRAMS, policy: config.SystemProfileSelectionPolicy_SELECT_DEFAULT},
}

func TestExpandDefaults(t *testing.T) {
	for _, tt := range expandDefaultsTest {
		t.Run(fmt.Sprintf("ReportType_%v", tt.ty), func(t *testing.T) {
			rep := config.ReportDefinition{
				ReportType:             tt.ty,
				SystemProfileSelection: config.SystemProfileSelectionPolicy_SELECT_DEFAULT,
			}

			expandDefaultsForCobalt11Report(&rep)

			if rep.SystemProfileSelection != tt.policy {
				t.Errorf("saw unexpected SystemProfileSelection, got %v, expected %v", rep.SystemProfileSelection, tt.policy)
			}
		})
	}
}

func TestNoOverride(t *testing.T) {
	for _, tt := range expandDefaultsTest {
		t.Run(fmt.Sprintf("ReportType_%v", tt.ty), func(t *testing.T) {
			rep := config.ReportDefinition{
				ReportType:             tt.ty,
				SystemProfileSelection: config.SystemProfileSelectionPolicy_SELECT_FIRST,
			}
			if tt.policy == rep.SystemProfileSelection {
				rep.SystemProfileSelection = config.SystemProfileSelectionPolicy_SELECT_LAST
			}

			expandDefaultsForCobalt11Report(&rep)

			if rep.SystemProfileSelection == tt.policy {
				t.Errorf("explicitly set SystemProfileSelection got overridden")
			}
		})
	}

}
