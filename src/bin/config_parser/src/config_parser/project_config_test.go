// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_parser

import (
	"strings"
	"testing"

	"config"

	"github.com/google/go-cmp/cmp"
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
		{
			name: "camel_case_de_identified_only_config",
			yaml: `
project_defaults:
  deIdentifiedOnlyConfig:
    de_identification_only_project: true
metric_definitions:
- metric_name: the_metric_name
  id: 1
`,
			wantSubstrs: []string{`project_defaults: use the proto field name "de_identified_only_config", not "deIdentifiedOnlyConfig"`},
		},
		{
			name: "camel_case_de_identification_only_project",
			yaml: `
project_defaults:
  de_identified_only_config:
    deIdentificationOnlyProject: true
metric_definitions:
- metric_name: the_metric_name
  id: 1
`,
			wantSubstrs: []string{`project_defaults.de_identified_only_config: use the proto field name "de_identification_only_project", not "deIdentificationOnlyProject"`},
		},
		{
			name: "camel_case_max_release_stage",
			yaml: `
project_defaults:
  de_identified_only_config:
    de_identification_only_project: true
    maxReleaseStage: GA
metric_definitions:
- metric_name: the_metric_name
  id: 1
`,
			wantSubstrs: []string{`project_defaults.de_identified_only_config: use the proto field name "max_release_stage", not "maxReleaseStage"`},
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

// A file that uses system_profile_presets and project_defaults.system_profile_preset
// compiles to the same registry as the same file with every field written on
// each report.
func TestParseProjectConfigDataSystemProfilePresets(t *testing.T) {
	withProfiles := `
project_defaults:
  system_profile_preset: device
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME, PRODUCT_NAME]
  experiment:
    system_profile_field: [BOARD_NAME, COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
    single_experiment_id_per_row: true
    experiment_id: [12345, 12346]
  dedicated_experiment:
    system_profile_field: [BOARD_NAME, COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
metric_definitions:
- id: 1
  metric_name: daily_usage
  metric_type: OCCURRENCE
  reports:
  - report_name: daily_device_counts
    id: 1
  - report_name: experiment_counts
    id: 2
    system_profile_preset: experiment
  - report_name: dedicated_experiment_counts
    id: 3
    system_profile_preset: dedicated_experiment
    experiment_id: [12347]
    cookie_bucket_scope: my_study
  - report_name: arch_counts
    id: 4
    system_profile_field: [ARCH]
  - report_name: no_profile_counts
    id: 5
    system_profile_field: []
`
	explicit := `
metric_definitions:
- id: 1
  metric_name: daily_usage
  metric_type: OCCURRENCE
  reports:
  - report_name: daily_device_counts
    id: 1
    system_profile_field: [BOARD_NAME, PRODUCT_NAME]
  - report_name: experiment_counts
    id: 2
    system_profile_field: [BOARD_NAME, COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
    single_experiment_id_per_row: true
    experiment_id: [12345, 12346]
  - report_name: dedicated_experiment_counts
    id: 3
    system_profile_field: [BOARD_NAME, COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
    experiment_id: [12347]
    cookie_bucket_scope: my_study
  - report_name: arch_counts
    id: 4
    system_profile_field: [ARCH]
  - report_name: no_profile_counts
    id: 5
`
	compile := func(name, y string) config.CobaltRegistry {
		c := ProjectConfigData{CustomerId: 1, ProjectId: 10, CustomerName: "customer_name", ProjectName: "project_name"}
		if err := parseProjectConfigData(y, &c); err != nil {
			t.Fatalf("parseProjectConfigData(%s) unexpected error: %v", name, err)
		}
		configs := []ProjectConfigData{c}
		ExpandDefaults(configs)
		return MergeConfigs(configs)
	}
	got := compile("withProfiles", withProfiles)
	want := compile("explicit", explicit)
	if !proto.Equal(&want, &got) {
		t.Errorf("MergeConfigs(withProfiles) differs from MergeConfigs(explicit):\nwant:\n%s\ngot:\n%s", prototext.Format(&want), prototext.Format(&got))
	}
}

func TestParseProjectConfigDataSystemProfilePresetsErrors(t *testing.T) {
	const reports = `
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
`
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "unknown_profile_in_project_defaults",
			yaml: `
project_defaults:
  system_profile_preset: missing
` + reports,
			wantErr: `project_defaults: unknown system_profile_preset "missing"`,
		},
		{
			name: "unknown_profile_on_report",
			yaml: reports + `    system_profile_preset: missing
`,
			wantErr: `metric "m1", report "r1": unknown system_profile_preset "missing"`,
		},
		{
			name: "unused_profile",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
` + reports,
			wantErr: `unused system_profile_preset "device"`,
		},
		{
			name: "profile_not_a_mapping",
			yaml: `
system_profile_presets:
  device: [BOARD_NAME]
` + reports,
			wantErr: `system_profile_preset "device" must be a non-empty mapping`,
		},
		{
			name: "empty_profile",
			yaml: `
system_profile_presets:
  device: {}
` + reports,
			wantErr: `system_profile_preset "device" must be a non-empty mapping`,
		},
		{
			name: "cookie_bucket_scope_not_allowed",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
    cookie_bucket_scope: my_study
` + reports,
			wantErr: `system_profile_preset "device" may not set "cookie_bucket_scope"; a system profile preset may set only experiment_id, num_cookie_buckets, single_experiment_id_per_row, system_profile_field`,
		},
		{
			name: "json_name_system_profile_presets",
			yaml: `
systemProfilePresets:
  device:
    system_profile_field: [BOARD_NAME]
` + reports,
			wantErr: `use "system_profile_presets", not "systemProfilePresets"`,
		},
		{
			name: "json_name_system_profile_preset_on_report",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
` + reports + `    systemProfilePreset: device
`,
			wantErr: `metric "m1", report "r1": use "system_profile_preset", not "systemProfilePreset"`,
		},
		{
			name: "json_name_inside_profile",
			yaml: `
system_profile_presets:
  device:
    systemProfileField: [BOARD_NAME]
` + reports,
			wantErr: `system_profile_preset "device": use the proto field name "system_profile_field", not "systemProfileField"`,
		},
		{
			name: "json_name_in_project_defaults",
			yaml: `
project_defaults:
  systemProfilePreset: device
` + reports,
			wantErr: `project_defaults: use the proto field name "system_profile_preset", not "systemProfilePreset"`,
		},
		{
			name: "missing_system_profile_field",
			yaml: `
system_profile_presets:
  experiment:
    single_experiment_id_per_row: true
` + reports,
			wantErr: `system_profile_preset "experiment": must set a non-empty system_profile_field`,
		},
		{
			name: "empty_system_profile_field",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: []
` + reports,
			wantErr: `system_profile_preset "device": must set a non-empty system_profile_field`,
		},
		{
			name: "num_cookie_buckets_without_cookie_bucket",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
    num_cookie_buckets: 20
` + reports,
			wantErr: `system_profile_preset "device": num_cookie_buckets needs COOKIE_BUCKET in system_profile_field`,
		},
		{
			name: "num_cookie_buckets_zero",
			yaml: `
system_profile_presets:
  experiment:
    system_profile_field: [COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 0
` + reports,
			wantErr: `system_profile_preset "experiment": num_cookie_buckets must be 20`,
		},
		{
			name: "num_cookie_buckets_not_20",
			yaml: `
system_profile_presets:
  experiment:
    system_profile_field: [COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 10
` + reports,
			wantErr: `system_profile_preset "experiment": num_cookie_buckets must be 20`,
		},
		{
			name: "single_experiment_id_per_row_without_experiment_ids",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
    single_experiment_id_per_row: false
` + reports,
			wantErr: `system_profile_preset "device": single_experiment_id_per_row needs EXPERIMENT_IDS in system_profile_field`,
		},
		{
			name: "experiment_id_without_experiment_ids",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [BOARD_NAME]
    experiment_id: [12345]
` + reports,
			wantErr: `system_profile_preset "device": experiment_id needs EXPERIMENT_IDS in system_profile_field`,
		},
		{
			name: "experiment_id_without_split_rows",
			yaml: `
system_profile_presets:
  experiment:
    system_profile_field: [EXPERIMENT_IDS]
    experiment_id: [12345]
` + reports,
			wantErr: `system_profile_preset "experiment": experiment_id needs single_experiment_id_per_row: true`,
		},
		{
			name: "empty_experiment_id",
			yaml: `
system_profile_presets:
  experiment:
    system_profile_field: [EXPERIMENT_IDS]
    single_experiment_id_per_row: true
    experiment_id: []
` + reports,
			wantErr: `system_profile_preset "experiment": experiment_id must not be empty`,
		},
		{
			name: "invalid_enum_in_profile",
			yaml: `
system_profile_presets:
  device:
    system_profile_field: [NOT_A_FIELD]
` + reports,
			wantErr: `system_profile_preset "device": proto:`,
		},
		{
			name: "report_overrides_its_profile",
			yaml: `
system_profile_presets:
  experiment:
    system_profile_field: [COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
` + reports + `    system_profile_preset: experiment
    num_cookie_buckets: 20
`,
			wantErr: `metric "m1", report "r1": report using system_profile_preset "experiment" may not also set num_cookie_buckets`,
		},
		{
			name: "report_conflicts_with_default_profile",
			yaml: `
project_defaults:
  system_profile_preset: experiment
system_profile_presets:
  experiment:
    system_profile_field: [COOKIE_BUCKET, EXPERIMENT_IDS]
    num_cookie_buckets: 20
` + reports + `    num_cookie_buckets: 20
`,
			wantErr: `metric "m1", report "r1": report may not set num_cookie_buckets, which project_defaults.system_profile_preset "experiment" sets`,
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

// A file that uses aggregation_presets compiles to the same registry as the
// same file with each preset field written on every report. A field the report
// writes itself replaces the preset's value.
func TestParseProjectConfigDataAggregationPresets(t *testing.T) {
	withPresets := `
aggregation_presets:
  unique_devices_daily:
    report_type: UNIQUE_DEVICE_COUNTS
    system_profile_selection: SELECT_LAST
    local_aggregation_period: WINDOW_1_DAY
    local_aggregation_procedure: AT_LEAST_ONCE
metric_definitions:
- id: 1
  metric_name: daily_usage
  metric_type: OCCURRENCE
  reports:
  - report_name: daily_device_counts
    id: 1
    aggregation_preset: unique_devices_daily
  - report_name: weekly_device_counts
    id: 2
    aggregation_preset: unique_devices_daily
    local_aggregation_period: WINDOW_7_DAYS
`
	explicit := `
metric_definitions:
- id: 1
  metric_name: daily_usage
  metric_type: OCCURRENCE
  reports:
  - report_name: daily_device_counts
    id: 1
    report_type: UNIQUE_DEVICE_COUNTS
    system_profile_selection: SELECT_LAST
    local_aggregation_period: WINDOW_1_DAY
    local_aggregation_procedure: AT_LEAST_ONCE
  - report_name: weekly_device_counts
    id: 2
    report_type: UNIQUE_DEVICE_COUNTS
    system_profile_selection: SELECT_LAST
    local_aggregation_period: WINDOW_7_DAYS
    local_aggregation_procedure: AT_LEAST_ONCE
`
	compile := func(name, y string) config.CobaltRegistry {
		c := ProjectConfigData{CustomerId: 1, ProjectId: 10, CustomerName: "customer_name", ProjectName: "project_name"}
		if err := parseProjectConfigData(y, &c); err != nil {
			t.Fatalf("parseProjectConfigData(%s) unexpected error: %v", name, err)
		}
		configs := []ProjectConfigData{c}
		ExpandDefaults(configs)
		return MergeConfigs(configs)
	}
	got := compile("withPresets", withPresets)
	want := compile("explicit", explicit)
	if !proto.Equal(&want, &got) {
		t.Errorf("MergeConfigs(withPresets) differs from MergeConfigs(explicit):\nwant:\n%s\ngot:\n%s", prototext.Format(&want), prototext.Format(&got))
	}
}

func TestParseProjectConfigDataAggregationPresetsErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "unknown_preset",
			yaml: `
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: non_existent
`,
			wantErr: `metric "m1", report "r1": unknown aggregation_preset "non_existent"`,
		},
		{
			name: "preset_with_invalid_value_overridden_by_every_report",
			yaml: `
aggregation_presets:
  daily:
    report_type: NOT_A_REPORT_TYPE
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
    report_type: UNIQUE_DEVICE_COUNTS
`,
			wantErr: `aggregation_preset "daily": proto:`,
		},
		{
			name: "unused_preset",
			yaml: `
aggregation_presets:
  unused_daily:
    report_type: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
`,
			wantErr: `unused aggregation_preset "unused_daily"`,
		},
		{
			name: "preset_not_a_mapping",
			yaml: `
aggregation_presets:
  daily: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" must be a non-empty mapping`,
		},
		{
			name: "preset_with_privacy_mechanism",
			yaml: `
aggregation_presets:
  daily:
    report_type: UNIQUE_DEVICE_COUNTS
    privacy_mechanism: DE_IDENTIFICATION
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" may not set "privacy_mechanism"`,
		},
		{
			name: "preset_with_id",
			yaml: `
aggregation_presets:
  daily:
    id: 99
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" may not set "id"`,
		},
		{
			name: "preset_with_system_profile_field",
			yaml: `
aggregation_presets:
  daily:
    report_type: UNIQUE_DEVICE_COUNTS
    system_profile_field: [BOARD_NAME]
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" may not set "system_profile_field"`,
		},
		{
			name: "preset_with_event_vector_buffer_max",
			yaml: `
aggregation_presets:
  daily:
    report_type: UNIQUE_DEVICE_COUNTS
    event_vector_buffer_max: 10
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" may not set "event_vector_buffer_max"`,
		},
		{
			name: "preset_with_misspelled_key",
			yaml: `
aggregation_presets:
  daily:
    report_typ: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily" may not set "report_typ"; an aggregation preset may set only local_aggregation_period, local_aggregation_procedure, local_aggregation_procedure_percentile_n, report_type, reporting_interval, system_profile_selection`,
		},
		{
			name: "preset_with_json_field_name",
			yaml: `
aggregation_presets:
  daily:
    reportType: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `aggregation_preset "daily": use the proto field name "report_type", not "reportType"`,
		},
		{
			name: "json_name_aggregation_presets",
			yaml: `
aggregationPresets:
  daily:
    report_type: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregation_preset: daily
`,
			wantErr: `use "aggregation_presets", not "aggregationPresets"`,
		},
		{
			name: "json_name_aggregation_preset_on_report",
			yaml: `
aggregation_presets:
  daily:
    report_type: UNIQUE_DEVICE_COUNTS
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    aggregationPreset: daily
`,
			wantErr: `metric "m1", report "r1": use "aggregation_preset", not "aggregationPreset"`,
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

// A misspelled entry in allowedAggregationPresetKeys would let no preset set
// that field and would go unnoticed until someone tried.
func TestAllowedAggregationPresetKeysAreReportDefinitionFields(t *testing.T) {
	fields := (&config.ReportDefinition{}).ProtoReflect().Descriptor().Fields()
	for k := range allowedAggregationPresetKeys {
		if fields.ByTextName(k) == nil {
			t.Errorf("allowedAggregationPresetKeys has %q, which is not a ReportDefinition field", k)
		}
	}
}

// A misspelled entry in allowedPrivacyPresetKeys or the shuffled_dp key sets
// would let no preset or report set that field and would go unnoticed until
// someone tried.
func TestAllowedPrivacyPresetKeysAreReportDefinitionFields(t *testing.T) {
	fields := (&config.ReportDefinition{}).ProtoReflect().Descriptor().Fields()
	for k := range allowedPrivacyPresetKeys {
		if fields.ByTextName(k) == nil {
			t.Errorf("allowedPrivacyPresetKeys has %q, which is not a ReportDefinition field", k)
		}
	}
	sdpFields := (&config.ReportDefinition_ShuffledDifferentialPrivacyConfig{}).ProtoReflect().Descriptor().Fields()
	for k := range allowedPrivacyPresetShuffledDpKeys {
		if sdpFields.ByTextName(k) == nil {
			t.Errorf("allowedPrivacyPresetShuffledDpKeys has %q, which is not a ShuffledDifferentialPrivacyConfig field", k)
		}
		if allowedReportShuffledDpKeysWithPreset[k] {
			t.Errorf("shuffled_dp key %q appears in both preset and report allowlists", k)
		}
	}
	for k := range allowedReportShuffledDpKeysWithPreset {
		if sdpFields.ByTextName(k) == nil {
			t.Errorf("allowedReportShuffledDpKeysWithPreset has %q, which is not a ShuffledDifferentialPrivacyConfig field", k)
		}
	}
}

// A file that uses privacy_presets compiles to the same registry as the same
// file with each preset's fields written on every report, and metrics whose
// reports all use a privacy_preset derive meta_data.max_release_stage from
// the highest stage among their reports.
func TestParseProjectConfigDataPrivacyPresets(t *testing.T) {
	withPresets := `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000}
  dogfood_dp:
    max_release_stage: DOGFOOD
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000}
  dogfood_deident:
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
  ga_deident:
    max_release_stage: GA
    privacy_mechanism: DE_IDENTIFICATION
    reporting_threshold: 1000000
metric_definitions:
- id: 1
  metric_name: mixed_with_inline
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - report_name: daily_ga_counts
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.0015}
    num_index_points: 1
    exempt_from_consent: true
  - report_name: daily_ga_custom_index
    id: 2
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.003, skip_poisson_mean_validation_test_only: true}
    num_index_points: 55
  - report_name: daily_dogfood_dp_counts
    id: 3
    privacy_preset: dogfood_dp
    shuffled_dp: {poisson_mean: 0.0015}
    num_index_points: 1
  - report_name: daily_dogfood_deident_counts
    id: 4
    privacy_preset: dogfood_deident
  - report_name: daily_ga_deident_counts
    id: 5
    privacy_preset: ga_deident
  - report_name: inline_deidentified_counts
    id: 6
    privacy_mechanism: DE_IDENTIFICATION
- id: 2
  metric_name: derives_ga_from_presets
  metric_type: OCCURRENCE
  reports:
  - report_name: ga_rep
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.0015}
    num_index_points: 1
  - report_name: dogfood_rep
    id: 2
    privacy_preset: dogfood_deident
- id: 3
  metric_name: derives_dogfood_from_presets
  metric_type: OCCURRENCE
  reports:
  - report_name: dogfood_only
    id: 1
    privacy_preset: dogfood_deident
- id: 4
  metric_name: keeps_explicit_metric_stage
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - report_name: dogfood_only
    id: 1
    privacy_preset: dogfood_deident
`
	explicit := `
metric_definitions:
- id: 1
  metric_name: mixed_with_inline
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - report_name: daily_ga_counts
    id: 1
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000, poisson_mean: 0.0015}
    num_index_points: 1
    exempt_from_consent: true
  - report_name: daily_ga_custom_index
    id: 2
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000, poisson_mean: 0.003, skip_poisson_mean_validation_test_only: true}
    num_index_points: 55
  - report_name: daily_dogfood_dp_counts
    id: 3
    max_release_stage: DOGFOOD
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000, poisson_mean: 0.0015}
    num_index_points: 1
  - report_name: daily_dogfood_deident_counts
    id: 4
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
  - report_name: daily_ga_deident_counts
    id: 5
    max_release_stage: GA
    privacy_mechanism: DE_IDENTIFICATION
    reporting_threshold: 1000000
  - report_name: inline_deidentified_counts
    id: 6
    privacy_mechanism: DE_IDENTIFICATION
- id: 2
  metric_name: derives_ga_from_presets
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - report_name: ga_rep
    id: 1
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000, poisson_mean: 0.0015}
    num_index_points: 1
  - report_name: dogfood_rep
    id: 2
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
- id: 3
  metric_name: derives_dogfood_from_presets
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: DOGFOOD
  reports:
  - report_name: dogfood_only
    id: 1
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
- id: 4
  metric_name: keeps_explicit_metric_stage
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - report_name: dogfood_only
    id: 1
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
`
	compile := func(name, y string) config.CobaltRegistry {
		c := ProjectConfigData{CustomerId: 1, ProjectId: 10, CustomerName: "customer_name", ProjectName: "project_name"}
		if err := parseProjectConfigData(y, &c); err != nil {
			t.Fatalf("parseProjectConfigData(%s) unexpected error: %v", name, err)
		}
		configs := []ProjectConfigData{c}
		ExpandDefaults(configs)
		return MergeConfigs(configs)
	}
	got := compile("withPresets", withPresets)
	want := compile("explicit", explicit)
	if !proto.Equal(&want, &got) {
		t.Errorf("MergeConfigs(withPresets) differs from MergeConfigs(explicit):\nwant:\n%s\ngot:\n%s", prototext.Format(&want), prototext.Format(&got))
	}
}

func TestPrivacyPresetMetricStageDerivationAndTracking(t *testing.T) {
	y := `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 10
  metric_name: m_mixed_inline
  reports:
  - report_name: r_preset
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.01}
    num_index_points: 1
  - report_name: r_inline
    id: 2
    privacy_mechanism: DE_IDENTIFICATION
- id: 20
  metric_name: m_all_preset
  reports:
  - report_name: r_preset_2
    id: 3
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.01}
    num_index_points: 1
- id: 30
  metric_name: m_no_reports
`
	c := ProjectConfigData{
		CustomerId:           1,
		ProjectId:            10,
		CustomerName:         "customer_name",
		ProjectName:          "project_name",
		PrivacyPresetReports: map[ReportKey]bool{{MetricId: 999, ReportId: 999}: true},
	}
	if err := parseProjectConfigData(y, &c); err != nil {
		t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
	}
	if !c.HasPrivacyPresets {
		t.Errorf("HasPrivacyPresets = false, want true")
	}
	want := map[ReportKey]bool{
		{MetricId: 10, ReportId: 1}: true,
		{MetricId: 20, ReportId: 3}: true,
	}
	if diff := cmp.Diff(want, c.PrivacyPresetReports); diff != "" {
		t.Errorf("PrivacyPresetReports diff (-want +got):\n%s", diff)
	}

	// ExpandDefaults on the full config first: m_mixed_inline has an inline
	// report so it must not derive a stage, while m_all_preset derives GA.
	full := c
	ExpandDefaults([]ProjectConfigData{full})
	if got := full.ProjectConfigFile.MetricDefinitions[0].GetMetaData().GetMaxReleaseStage(); got != config.ReleaseStage_RELEASE_STAGE_NOT_SET {
		t.Errorf("m_mixed_inline MaxReleaseStage = %v, want RELEASE_STAGE_NOT_SET", got)
	}
	if got := full.ProjectConfigFile.MetricDefinitions[1].GetMetaData().GetMaxReleaseStage(); got != config.ReleaseStage_GA {
		t.Errorf("m_all_preset MaxReleaseStage = %v, want GA", got)
	}
	if got := full.ProjectConfigFile.MetricDefinitions[2].GetMetaData().GetMaxReleaseStage(); got != config.ReleaseStage_RELEASE_STAGE_NOT_SET {
		t.Errorf("m_no_reports MaxReleaseStage = %v, want RELEASE_STAGE_NOT_SET", got)
	}

	// Re-parse and exclude metric 10 before ExpandDefaults: metric 20 must
	// still derive GA via its ID-keyed PrivacyPresetReports entry.
	var cFiltered ProjectConfigData
	cFiltered.CustomerId, cFiltered.ProjectId = 1, 10
	cFiltered.CustomerName, cFiltered.ProjectName = "customer_name", "project_name"
	if err := parseProjectConfigData(y, &cFiltered); err != nil {
		t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
	}
	configs, err := RemoveExcludedMetrics([]string{"1:10:10"}, []ProjectConfigData{cFiltered})
	if err != nil {
		t.Fatalf("RemoveExcludedMetrics() unexpected error: %v", err)
	}
	ExpandDefaults(configs)
	if got := configs[0].ProjectConfigFile.MetricDefinitions[0].GetMetaData().GetMaxReleaseStage(); got != config.ReleaseStage_GA {
		t.Errorf("m_all_preset after RemoveExcludedMetrics derived MaxReleaseStage = %v, want GA", got)
	}

	// Reusing ProjectConfigData for a file with no presets clears prior preset tracking.
	if err := parseProjectConfigData("metric_definitions:\n- id: 1\n  metric_name: plain\n", &c); err != nil {
		t.Fatalf("parseProjectConfigData(plain) unexpected error: %v", err)
	}
	if c.HasPrivacyPresets || len(c.PrivacyPresetReports) != 0 || c.HasNonDeIdentificationReport {
		t.Errorf("reused ProjectConfigData retained state: HasPrivacyPresets=%v PrivacyPresetReports=%v HasNonDeIdentificationReport=%v", c.HasPrivacyPresets, c.PrivacyPresetReports, c.HasNonDeIdentificationReport)
	}
}

func TestParseProjectConfigDataRecordsNonDeIdentificationBeforeExclude(t *testing.T) {
	y := `
metric_definitions:
- id: 1
  metric_name: dp_metric
  reports:
  - id: 1
    report_name: dp_rep
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000, poisson_mean: 0.01}
- id: 2
  metric_name: deident_metric
  reports:
  - id: 1
    report_name: deident_rep
    privacy_mechanism: DE_IDENTIFICATION
`
	c := ProjectConfigData{CustomerId: 1, ProjectId: 10, CustomerName: "customer_name", ProjectName: "project_name"}
	if err := parseProjectConfigData(y, &c); err != nil {
		t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
	}
	if !c.HasNonDeIdentificationReport {
		t.Fatalf("HasNonDeIdentificationReport = false, want true")
	}
	configs, err := RemoveExcludedMetrics([]string{"1:10:1"}, []ProjectConfigData{c})
	if err != nil {
		t.Fatalf("RemoveExcludedMetrics() unexpected error: %v", err)
	}
	if !configs[0].HasNonDeIdentificationReport {
		t.Errorf("RemoveExcludedMetrics() lost HasNonDeIdentificationReport")
	}
}

func TestParseProjectConfigDataPrivacyPresetsErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "unknown_privacy_preset",
			yaml: `
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: non_existent
`,
			wantErr: `metric "m1", report "r1": unknown privacy_preset "non_existent"`,
		},
		{
			name: "empty_privacy_preset_name",
			yaml: `
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ""
`,
			wantErr: `metric "m1", report "r1": privacy_preset must be a non-empty string`,
		},
		{
			name: "unused_privacy_preset",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
`,
			wantErr: `unused privacy_preset "ga_dp"`,
		},
		{
			name: "privacy_preset_not_a_mapping",
			yaml: `
privacy_presets:
  ga_dp: 1
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp" must be a non-empty mapping`,
		},
		{
			name: "privacy_preset_missing_max_release_stage",
			yaml: `
privacy_presets:
  ga_dp:
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": must set max_release_stage`,
		},
		{
			name: "privacy_preset_release_stage_not_set",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: RELEASE_STAGE_NOT_SET
    privacy_mechanism: DE_IDENTIFICATION
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": must set max_release_stage`,
		},
		{
			name: "privacy_preset_unknown_numeric_release_stage",
			yaml: `
privacy_presets:
  bad_stage:
    max_release_stage: 50
    privacy_mechanism: DE_IDENTIFICATION
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: bad_stage
`,
			wantErr: `privacy_preset "bad_stage": unknown max_release_stage 50`,
		},
		{
			name: "privacy_preset_missing_mechanism_and_shuffled_dp",
			yaml: `
privacy_presets:
  ga_only:
    max_release_stage: GA
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_only
`,
			wantErr: `privacy_preset "ga_only": must set shuffled_dp or privacy_mechanism: DE_IDENTIFICATION`,
		},
		{
			name: "privacy_preset_explicit_unspecified_mechanism",
			yaml: `
privacy_presets:
  bad:
    max_release_stage: GA
    privacy_mechanism: PRIVACY_MECHANISM_UNSPECIFIED
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: bad
`,
			wantErr: `privacy_preset "bad": privacy_mechanism must not be PRIVACY_MECHANISM_UNSPECIFIED`,
		},
		{
			name: "dp_preset_missing_shuffled_dp",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": must set shuffled_dp with reporting_threshold`,
		},
		{
			name: "dp_preset_missing_reporting_threshold",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": must set shuffled_dp with reporting_threshold`,
		},
		{
			name: "dp_preset_zero_reporting_threshold",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 0}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": must set shuffled_dp with reporting_threshold`,
		},
		{
			name: "dp_preset_non_positive_epsilon",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp.epsilon`,
		},
		{
			name: "dp_preset_out_of_range_delta",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1.0, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp.delta`,
		},
		{
			name: "dp_preset_with_poisson_mean",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000, poisson_mean: 0.01}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp may not set "poisson_mean"; a privacy preset's shuffled_dp may set only delta, epsilon, reporting_threshold`,
		},
		{
			name: "dp_preset_with_skip_poisson_mean_validation",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000, skip_poisson_mean_validation_test_only: true}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp may not set "skip_poisson_mean_validation_test_only"; a privacy preset's shuffled_dp may set only delta, epsilon, reporting_threshold`,
		},
		{
			name: "dp_preset_with_device_privacy_dependency_set",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000, device_privacy_dependency_set: V1}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp may not set "device_privacy_dependency_set"; a privacy preset's shuffled_dp may set only delta, epsilon, reporting_threshold`,
		},
		{
			name: "dp_preset_top_level_reporting_threshold",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
    reporting_threshold: 10000
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": set reporting_threshold inside shuffled_dp, not at top level`,
		},
		{
			name: "privacy_preset_with_num_index_points",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
    num_index_points: 1
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp" may not set "num_index_points"; a privacy preset may set only max_release_stage, privacy_mechanism, reporting_threshold, shuffled_dp`,
		},
		{
			name: "deident_preset_with_shuffled_dp",
			yaml: `
privacy_presets:
  bad:
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: bad
`,
			wantErr: `privacy_preset "bad": DE_IDENTIFICATION preset may not set shuffled_dp`,
		},
		{
			name: "deident_preset_zero_reporting_threshold",
			yaml: `
privacy_presets:
  bad:
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
    reporting_threshold: 0
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: bad
`,
			wantErr: `privacy_preset "bad": reporting_threshold must be > 0`,
		},
		{
			name: "privacy_preset_with_exempt_from_consent",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
    exempt_from_consent: true
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp" may not set "exempt_from_consent"; a privacy preset may set only max_release_stage, privacy_mechanism, reporting_threshold, shuffled_dp`,
		},
		{
			name: "privacy_preset_with_invalid_value",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: one, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": proto:`,
		},
		{
			name: "privacy_preset_with_json_field_name",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reportingThreshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `privacy_preset "ga_dp": shuffled_dp: use the proto field name "reporting_threshold", not "reportingThreshold"`,
		},
		{
			name: "json_name_privacy_presets",
			yaml: `
privacyPresets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
`,
			wantErr: `use "privacy_presets", not "privacyPresets"`,
		},
		{
			name: "json_name_privacy_preset_on_report",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacyPreset: ga_dp
`,
			wantErr: `metric "m1", report "r1": use "privacy_preset", not "privacyPreset"`,
		},
		{
			name: "report_with_privacy_preset_and_max_release_stage",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    max_release_stage: DOGFOOD
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "ga_dp" may not also set max_release_stage`,
		},
		{
			name: "report_with_privacy_preset_and_privacy_mechanism",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    privacy_mechanism: DE_IDENTIFICATION
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "ga_dp" may not also set privacy_mechanism`,
		},
		{
			name: "report_with_dp_preset_and_shuffled_dp_epsilon",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {epsilon: 2.0, poisson_mean: 0.01}
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "ga_dp" may not set shuffled_dp.epsilon; only poisson_mean, skip_poisson_mean_validation_test_only may be set on the report`,
		},
		{
			name: "report_with_dp_preset_and_shuffled_dp_reporting_threshold",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {reporting_threshold: 500, poisson_mean: 0.01}
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "ga_dp" may not set shuffled_dp.reporting_threshold; only poisson_mean, skip_poisson_mean_validation_test_only may be set on the report`,
		},
		{
			name: "report_with_dp_preset_and_non_map_shuffled_dp",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: null
`,
			wantErr: `metric "m1", report "r1": shuffled_dp must be a mapping`,
		},
		{
			name: "report_with_dp_preset_and_json_field_name_poisson_mean",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    shuffled_dp: {poissonMean: 0.01}
`,
			wantErr: `metric_definitions[0].reports[0].shuffled_dp: use the proto field name "poisson_mean", not "poissonMean"`,
		},
		{
			name: "report_with_deident_preset_and_shuffled_dp",
			yaml: `
privacy_presets:
  dogfood_deident:
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: dogfood_deident
    shuffled_dp: {poisson_mean: 0.01}
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "dogfood_deident" may not also set shuffled_dp`,
		},
		{
			name: "report_with_deident_preset_and_num_index_points",
			yaml: `
privacy_presets:
  dogfood_deident:
    max_release_stage: DOGFOOD
    privacy_mechanism: DE_IDENTIFICATION
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: dogfood_deident
    num_index_points: 5
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "dogfood_deident" may not also set num_index_points`,
		},
		{
			name: "report_with_privacy_preset_and_reporting_threshold",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    reporting_threshold: 50000
`,
			wantErr: `metric "m1", report "r1": report using privacy_preset "ga_dp" may not also set reporting_threshold`,
		},
		{
			name: "report_with_privacy_preset_and_json_field_name_num_index_points",
			yaml: `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0, delta: 1e-3, reporting_threshold: 10000}
metric_definitions:
- id: 1
  metric_name: m1
  reports:
  - report_name: r1
    id: 1
    privacy_preset: ga_dp
    numIndexPoints: 5
`,
			wantErr: `metric_definitions[0].reports[0]: use the proto field name "num_index_points", not "numIndexPoints"`,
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
