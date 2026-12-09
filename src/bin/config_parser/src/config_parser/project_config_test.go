// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_parser

import (
	"strings"
	"testing"

	"config"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

// Basic test for parseProjectConfigData.
func TestParseProjectConfigData(t *testing.T) {
	y := `
metric_definitions:
- metric_name: the_metric_name
  id: 1
  time_zone_policy: UTC
  reports:
  - report_name: the_report
    id: 10
    report_type: FLEETWIDE_OCCURRENCE_COUNTS
  - report_name: the_other_report
    id: 20
    report_type: HOURLY_VALUE_NUMERIC_STATS
- metric_name: the_other_metric_name
  id: 2
  time_zone_policy: LOCAL
  reports:
  - report_name: the_report
    id: 10
    report_type: HOURLY_VALUE_NUMERIC_STATS
`
	c := ProjectConfigData{
		CustomerId:   1,
		ProjectId:    10,
		CustomerName: "customer_name",
		ProjectName:  "project_name",
	}

	if err := parseProjectConfigData(y, &c); err != nil {
		t.Error(err)
	}

	e := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{
			{
				CustomerId:     1,
				ProjectId:      10,
				MetricName:     "the_metric_name",
				Id:             1,
				TimeZonePolicy: config.MetricDefinition_UTC,
				Reports: []*config.ReportDefinition{
					{
						ReportName: "the_report",
						Id:         10,
						ReportType: config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
					},
					{
						ReportName: "the_other_report",
						Id:         20,
						ReportType: config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS,
					},
				},
			},
			{
				CustomerId:     1,
				ProjectId:      10,
				MetricName:     "the_other_metric_name",
				Id:             2,
				TimeZonePolicy: config.MetricDefinition_LOCAL,
				Reports: []*config.ReportDefinition{
					{
						ReportName: "the_report",
						Id:         10,
						ReportType: config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS,
					},
				},
			},
		},
	}

	if !proto.Equal(&e, c.ProjectConfigFile) {
		t.Errorf("%v\n!=\n%v", prototext.Format(&e), prototext.Format(c.ProjectConfigFile))
	}

}

// Tests that we catch non-unique encoding ids.
func TestParseProjectConfigDataUniqueEncodingIds(t *testing.T) {
	y := `
metric_configs:
- id: 1
  name: metric_name
  time_zone_policy: UTC
- id: 2
  name: other_metric_name
  time_zone_policy: LOCAL
encoding_configs:
- id: 1
  basic_rappor:
    prob_0_becomes_1: 0.5
    prob_1_stays_1: 0.5
- id: 1
report_configs:
- id: 1
  metric_id: 5
- id: 2
`

	c := ProjectConfigData{
		CustomerId: 1,
		ProjectId:  10,
	}

	if err := parseProjectConfigData(y, &c); err == nil {
		t.Error("Accepted non-unique encoding id.")
	}
}

// protojson accepts JSON (camelCase) field names, but the parser rejects them
// so checks that read the YAML before unmarshaling see every key.
func TestParseProjectConfigDataRejectsJSONFieldNames(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "top_level",
			yaml: `
metricDefinitions:
- metric_name: the_metric_name
  id: 1
`,
			wantErr: `use the proto field name "metric_definitions", not "metricDefinitions"`,
		},
		{
			name: "metric",
			yaml: `
metric_definitions:
- metricName: the_metric_name
  id: 1
`,
			wantErr: `metric_definitions[0]: use the proto field name "metric_name", not "metricName"`,
		},
		{
			name: "report",
			yaml: `
metric_definitions:
- metric_name: the_metric_name
  id: 1
  reports:
  - report_name: the_report
    id: 1
    privacyMechanism: DE_IDENTIFICATION
`,
			wantErr: `metric_definitions[0].reports[0]: use the proto field name "privacy_mechanism", not "privacyMechanism"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ProjectConfigData{CustomerId: 1, ProjectId: 10, CustomerName: "customer_name", ProjectName: "project_name"}
			err := parseProjectConfigData(tt.yaml, &c)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("parseProjectConfigData(%s) = %v, want error containing %q", tt.name, err, tt.wantErr)
			}
		})
	}
}

// Test for verifying that privacy maencahism and privacy config are parsed
// correctly if present.
func TestParseProjectConfigDataWithPrivacyMechanismAndConfig(t *testing.T) {
	y := `
metric_definitions:
- metric_name: the_metric_name
  id: 1
  time_zone_policy: UTC
  reports:
  - report_name: the_report
    id: 10
    report_type: FLEETWIDE_OCCURRENCE_COUNTS
    privacy_mechanism: DE_IDENTIFICATION
  - report_name: the_other_report
    id: 20
    report_type: HOURLY_VALUE_NUMERIC_STATS
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
    shuffled_dp:
      epsilon: 1
      delta: 0.001
      reporting_threshold: 10000
      poisson_mean: 1
      device_privacy_dependency_set: V1
`
	c := ProjectConfigData{
		CustomerId:   1,
		ProjectId:    10,
		CustomerName: "customer_name",
		ProjectName:  "project_name",
	}

	if err := parseProjectConfigData(y, &c); err != nil {
		t.Error(err)
	}

	e := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{
			{
				CustomerId:     1,
				ProjectId:      10,
				MetricName:     "the_metric_name",
				Id:             1,
				TimeZonePolicy: config.MetricDefinition_UTC,
				Reports: []*config.ReportDefinition{
					{
						ReportName:       "the_report",
						Id:               10,
						ReportType:       config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
						PrivacyMechanism: config.ReportDefinition_DE_IDENTIFICATION,
					},
					{
						ReportName:       "the_other_report",
						Id:               20,
						ReportType:       config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS,
						PrivacyMechanism: config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
						PrivacyConfig: &config.ReportDefinition_ShuffledDp{
							ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
								Epsilon:                    1,
								Delta:                      0.001,
								ReportingThreshold:         10000,
								PoissonMean:                1,
								DevicePrivacyDependencySet: config.ReportDefinition_ShuffledDifferentialPrivacyConfig_V1,
							},
						},
					},
				},
			},
		},
	}

	if !proto.Equal(&e, c.ProjectConfigFile) {
		t.Errorf("%v\n!=\n%v", prototext.Format(&e), prototext.Format(c.ProjectConfigFile))
	}
}

func TestParseProjectConfigDataProjectDefaults(t *testing.T) {
	y := `
project_defaults:
  expiration_date: "2026/05/04"
metric_definitions:
- metric_name: inherited_metric
  id: 1
  meta_data:
    max_release_stage: GA
`
	c := ProjectConfigData{
		CustomerId:   1,
		ProjectId:    10,
		CustomerName: "customer_name",
		ProjectName:  "project_name",
	}
	if err := parseProjectConfigData(y, &c); err != nil {
		t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
	}
	if got := c.ProjectConfigFile.GetProjectDefaults().GetExpirationDate(); got != "2026/05/04" {
		t.Errorf("parseProjectConfigData() ProjectConfigFile.ProjectDefaults.ExpirationDate = %q, want %q", got, "2026/05/04")
	}

	ExpandDefaults([]ProjectConfigData{c})
	m := c.ProjectConfigFile.MetricDefinitions[0]
	if got := m.GetMetaData().GetExpirationDate(); got != "2026/05/04" {
		t.Errorf("ExpandDefaults() inherited_metric ExpirationDate = %q, want %q", got, "2026/05/04")
	}
	if got := m.GetMetaData().GetMaxReleaseStage(); got != config.ReleaseStage_GA {
		t.Errorf("ExpandDefaults() inherited_metric MaxReleaseStage = %v, want %v", got, config.ReleaseStage_GA)
	}
}

func TestParseProjectConfigDataProjectDefaultsErrors(t *testing.T) {
	tests := []struct {
		name        string
		yaml        string
		wantSubstrs []string
	}{
		{
			name: "max_release_stage_in_project_defaults",
			yaml: `
project_defaults:
  expiration_date: "2026/05/04"
  max_release_stage: GA
metric_definitions:
- metric_name: the_metric_name
  id: 1
`,
			wantSubstrs: []string{`unknown field "max_release_stage"`},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := ProjectConfigData{
				CustomerId:   1,
				ProjectId:    10,
				CustomerName: "customer_name",
				ProjectName:  "project_name",
			}
			err := parseProjectConfigData(tc.yaml, &c)
			if err == nil {
				t.Fatalf("parseProjectConfigData() for %q = nil, want error containing %v", tc.name, tc.wantSubstrs)
			}
			for _, sub := range tc.wantSubstrs {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("parseProjectConfigData() for %q: error = %q, missing substring %q", tc.name, err.Error(), sub)
				}
			}
		})
	}
}

func TestParseProjectConfigDataProjectDefaultsAlsoLogLocally(t *testing.T) {
	y := `
project_defaults:
  also_log_locally: true
metric_definitions:
- metric_name: inherits
  id: 1
  meta_data:
    max_release_stage: GA
    expiration_date: "2026/05/04"
# Proto3 can't tell an explicit false from an unset field without checking the
# raw YAML, so explicit false still inherits true. That isn't necessarily the
# desired behavior, but it doesn't matter much because also_log_locally isn't
# meant to be checked in anyway.
- metric_name: explicit_false_still_logs
  id: 2
  meta_data:
    max_release_stage: GA
    expiration_date: "2026/05/04"
    also_log_locally: false
`
	c := ProjectConfigData{
		CustomerId:   1,
		ProjectId:    10,
		CustomerName: "customer_name",
		ProjectName:  "project_name",
	}
	if err := parseProjectConfigData(y, &c); err != nil {
		t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
	}
	ExpandDefaults([]ProjectConfigData{c})
	for _, m := range c.ProjectConfigFile.MetricDefinitions {
		if !m.GetMetaData().GetAlsoLogLocally() {
			t.Errorf("ExpandDefaults() metric %q AlsoLogLocally = false, want true from the file-level default", m.MetricName)
		}
	}
}
