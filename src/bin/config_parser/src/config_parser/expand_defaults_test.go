package config_parser

import (
	"config"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func TestExpandEventVectorBufferMax(t *testing.T) {
	rep := config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_SELECT_FIRST,
		EventVectorBufferMax:      0,
	}
	expandDefaultsForReport(&rep)
	if rep.EventVectorBufferMax != 1 {
		t.Errorf("Failed to set EventVectorBufferMax to default")
	}

	rep = config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_SELECT_FIRST,
		EventVectorBufferMax:      100,
	}
	expandDefaultsForReport(&rep)
	if rep.EventVectorBufferMax != 100 {
		t.Errorf("Overrode EventVectorBufferMax from the value set in the registry")
	}

	rep = config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_AT_LEAST_ONCE,
		EventVectorBufferMax:      0,
	}
	expandDefaultsForReport(&rep)
	if rep.EventVectorBufferMax == 1 {
		t.Errorf("Expanded EventVectorBufferMax default for non SELECT_FIRST procedure")
	}
}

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

	{ty: config.ReportDefinition_UNIQUE_DEVICE_COUNTS, policy: config.SystemProfileSelectionPolicy_SYSTEM_PROFILE_SELECTION_POLICY_UNSET},
	{ty: config.ReportDefinition_UNIQUE_DEVICE_HISTOGRAMS, policy: config.SystemProfileSelectionPolicy_SYSTEM_PROFILE_SELECTION_POLICY_UNSET},
	{ty: config.ReportDefinition_HOURLY_VALUE_HISTOGRAMS, policy: config.SystemProfileSelectionPolicy_SYSTEM_PROFILE_SELECTION_POLICY_UNSET},
}

func TestExpandSystemProfileSelectionDefaults(t *testing.T) {
	for _, tt := range expandDefaultsTest {
		t.Run(fmt.Sprintf("ReportType_%v", tt.ty), func(t *testing.T) {
			rep := config.ReportDefinition{
				ReportType:             tt.ty,
				SystemProfileSelection: config.SystemProfileSelectionPolicy_SYSTEM_PROFILE_SELECTION_POLICY_UNSET,
			}

			expandDefaultsForReport(&rep)

			if rep.SystemProfileSelection != tt.policy {
				t.Errorf("saw unexpected SystemProfileSelection, got %v, expected %v", rep.SystemProfileSelection, tt.policy)
			}
		})
	}
}

func TestNoOverrideSystemProfileSelectionDefaults(t *testing.T) {
	for _, tt := range expandDefaultsTest {
		t.Run(fmt.Sprintf("ReportType_%v", tt.ty), func(t *testing.T) {
			rep := config.ReportDefinition{
				ReportType:             tt.ty,
				SystemProfileSelection: config.SystemProfileSelectionPolicy_SELECT_FIRST,
			}
			if tt.policy == rep.SystemProfileSelection {
				rep.SystemProfileSelection = config.SystemProfileSelectionPolicy_SELECT_LAST
			}

			expandDefaultsForReport(&rep)

			if rep.SystemProfileSelection == tt.policy {
				t.Errorf("explicitly set SystemProfileSelection got overridden")
			}
		})
	}

}

type privacyMechanismCase struct {
	name   string
	report *config.ReportDefinition
	want   config.ReportDefinition_PrivacyMechanism
}

func runPrivacyMechanismCases(t *testing.T, tests []privacyMechanismCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			expandDefaultsForReport(tc.report)
			if got := tc.report.PrivacyMechanism; got != tc.want {
				t.Errorf("expandDefaultsForReport() for %q: PrivacyMechanism = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

// A report that sets shuffled_dp but leaves out privacy_mechanism: the parser
// fills in SHUFFLED_DIFFERENTIAL_PRIVACY.
func TestExpandDefaultsPrivacyMechanism(t *testing.T) {
	runPrivacyMechanismCases(t, []privacyMechanismCase{
		{
			name: "shuffled_dp_present_derives_shuffled_differential_privacy",
			report: &config.ReportDefinition{
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						Epsilon:            1.0,
						Delta:              0.001,
						ReportingThreshold: 10000,
						PoissonMean:        0.01,
					},
				},
			},
			want: config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
		},
	})
}

// Reports with no privacy_mechanism and no shuffled_dp, or with an explicit
// mechanism: the parser leaves privacy_mechanism alone, so the validator still
// rejects a missing mechanism or DE_IDENTIFICATION with shuffled_dp.
func TestExpandDefaultsLeavesOtherPrivacyMechanismsForValidator(t *testing.T) {
	runPrivacyMechanismCases(t, []privacyMechanismCase{
		{
			name:   "shuffled_dp_absent_leaves_privacy_mechanism_unset",
			report: &config.ReportDefinition{},
			want:   config.ReportDefinition_PRIVACY_MECHANISM_UNSPECIFIED,
		},
		{
			name: "explicit_de_identification_not_overridden_even_with_shuffled_dp",
			report: &config.ReportDefinition{
				PrivacyMechanism: config.ReportDefinition_DE_IDENTIFICATION,
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						ReportingThreshold: 10000,
					},
				},
			},
			want: config.ReportDefinition_DE_IDENTIFICATION,
		},
	})
}

type reportingThresholdCase struct {
	name               string
	report             *config.ReportDefinition
	wantReportThresh   uint32
	wantShuffledThresh uint32
}

func runReportingThresholdCases(t *testing.T, tests []reportingThresholdCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			expandDefaultsForReport(tc.report)
			if got := tc.report.ReportingThreshold; got != tc.wantReportThresh {
				t.Errorf("expandDefaultsForReport() for %q: ReportingThreshold = %d, want %d", tc.name, got, tc.wantReportThresh)
			}
			if got := tc.report.GetShuffledDp().GetReportingThreshold(); got != tc.wantShuffledThresh {
				t.Errorf("expandDefaultsForReport() for %q: ShuffledDp.ReportingThreshold = %d, want %d", tc.name, got, tc.wantShuffledThresh)
			}
		})
	}
}

// A shuffled DP report that writes its reporting threshold in only one of the
// two places: the parser copies it to the other.
func TestExpandDefaultsReportingThreshold(t *testing.T) {
	runReportingThresholdCases(t, []reportingThresholdCase{
		{
			name: "shuffled_dp_threshold_copied_to_report",
			report: &config.ReportDefinition{
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						Epsilon:            1.0,
						Delta:              0.001,
						ReportingThreshold: 10000,
						PoissonMean:        0.01,
					},
				},
			},
			wantReportThresh:   10000,
			wantShuffledThresh: 10000,
		},
		{
			name: "report_threshold_copied_into_shuffled_dp_when_unset",
			report: &config.ReportDefinition{
				ReportingThreshold: 5000,
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						Epsilon:     1.0,
						Delta:       0.001,
						PoissonMean: 0.01,
					},
				},
			},
			wantReportThresh:   5000,
			wantShuffledThresh: 5000,
		},
	})
}

// Thresholds the validator rejects or doesn't check: the parser leaves the
// written values alone.
func TestExpandDefaultsLeavesOtherThresholdsForValidator(t *testing.T) {
	runReportingThresholdCases(t, []reportingThresholdCase{
		{
			name: "mismatched_explicit_thresholds_left_untouched_for_validator",
			report: &config.ReportDefinition{
				ReportingThreshold: 5000,
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						ReportingThreshold: 10000,
					},
				},
			},
			wantReportThresh:   5000,
			wantShuffledThresh: 10000,
		},
		{
			name: "report_threshold_without_shuffled_dp_left_untouched",
			report: &config.ReportDefinition{
				ReportingThreshold: 5000,
			},
			wantReportThresh:   5000,
			wantShuffledThresh: 0,
		},
	})
}

// The parser sets OTHER_TIME_ZONE only when other_time_zone is set and
// time_zone_policy is left out. An explicit UTC or LOCAL next to
// other_time_zone is kept as written, so the validator still reports it.
func TestParseProjectConfigDataTimeZonePolicy(t *testing.T) {
	tests := []struct {
		name       string
		yaml       string
		wantPolicy config.MetricDefinition_TimeZonePolicy
	}{
		{
			name: "omitted_time_zone_policy_with_other_time_zone_derives_other_time_zone",
			yaml: `
metric_definitions:
- metric_name: m1
  id: 1
  other_time_zone: "America/Los_Angeles"
`,
			wantPolicy: config.MetricDefinition_OTHER_TIME_ZONE,
		},
		{
			name: "omitted_other_time_zone_leaves_utc",
			yaml: `
metric_definitions:
- metric_name: m1
  id: 1
`,
			wantPolicy: config.MetricDefinition_UTC,
		},
		{
			name: "empty_other_time_zone_leaves_utc",
			yaml: `
metric_definitions:
- metric_name: m1
  id: 1
  other_time_zone: ""
`,
			wantPolicy: config.MetricDefinition_UTC,
		},
		{
			name: "explicit_utc_with_other_time_zone_preserved_for_validator_error",
			yaml: `
metric_definitions:
- metric_name: m1
  id: 1
  time_zone_policy: UTC
  other_time_zone: "America/Los_Angeles"
`,
			wantPolicy: config.MetricDefinition_UTC,
		},
		{
			name: "explicit_local_with_other_time_zone_preserved_for_validator_error",
			yaml: `
metric_definitions:
- metric_name: m1
  id: 1
  time_zone_policy: LOCAL
  other_time_zone: "America/Los_Angeles"
`,
			wantPolicy: config.MetricDefinition_LOCAL,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := ProjectConfigData{
				CustomerId:   1,
				ProjectId:    10,
				CustomerName: "fuchsia",
				ProjectName:  "local_storage",
			}
			if err := parseProjectConfigData(tc.yaml, &c); err != nil {
				t.Fatalf("parseProjectConfigData() for %q: unexpected error: %v", tc.name, err)
			}
			metrics := c.ProjectConfigFile.MetricDefinitions
			if len(metrics) != 1 {
				t.Fatalf("parseProjectConfigData() for %q parsed %d metrics, want 1", tc.name, len(metrics))
			}
			if got := metrics[0].TimeZonePolicy; got != tc.wantPolicy {
				t.Errorf("parseProjectConfigData() for %q: TimeZonePolicy = %v, want %v", tc.name, got, tc.wantPolicy)
			}
		})
	}
}

// --exclude_metric removes metrics after parsing and before ExpandDefaults.
// Each remaining metric must keep the time_zone_policy that its own YAML entry
// implies, not the one of the metric that used to be at its position.
func TestTimeZonePolicySurvivesExcludedMetrics(t *testing.T) {
	tests := []struct {
		name       string
		yaml       string
		wantPolicy config.MetricDefinition_TimeZonePolicy
	}{
		{
			name: "omitted_policy_after_excluded_explicit_policy_derives_other_time_zone",
			yaml: `
metric_definitions:
- metric_name: excluded
  id: 1
  time_zone_policy: LOCAL
- metric_name: kept
  id: 2
  other_time_zone: "America/Los_Angeles"
`,
			wantPolicy: config.MetricDefinition_OTHER_TIME_ZONE,
		},
		{
			name: "explicit_utc_after_excluded_omitted_policy_preserved_for_validator",
			yaml: `
metric_definitions:
- metric_name: excluded
  id: 1
- metric_name: kept
  id: 2
  time_zone_policy: UTC
  other_time_zone: "America/Los_Angeles"
`,
			wantPolicy: config.MetricDefinition_UTC,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := ProjectConfigData{
				CustomerId:   1,
				ProjectId:    10,
				CustomerName: "fuchsia",
				ProjectName:  "local_storage",
			}
			if err := parseProjectConfigData(tc.yaml, &c); err != nil {
				t.Fatalf("parseProjectConfigData() for %q: unexpected error: %v", tc.name, err)
			}
			configs, err := RemoveExcludedMetrics([]string{"1:10:1"}, []ProjectConfigData{c})
			if err != nil {
				t.Fatalf("RemoveExcludedMetrics() for %q: unexpected error: %v", tc.name, err)
			}
			ExpandDefaults(configs)
			metrics := configs[0].ProjectConfigFile.MetricDefinitions
			if len(metrics) != 1 || metrics[0].MetricName != "kept" {
				t.Fatalf("RemoveExcludedMetrics() for %q left %v, want only metric \"kept\"", tc.name, metrics)
			}
			if got := metrics[0].TimeZonePolicy; got != tc.wantPolicy {
				t.Errorf("parseProjectConfigData() then RemoveExcludedMetrics() for %q: TimeZonePolicy of metric \"kept\" = %v, want %v", tc.name, got, tc.wantPolicy)
			}
		})
	}
}

func TestExpandDefaultsForStructMetricNameAndId(t *testing.T) {
	fieldName := "field_name"
	r := &config.ReportDefinition{
		Aggregates: []*config.ReportDefinition_AggregateDefinition{
			&config.ReportDefinition_AggregateDefinition{
				// Neither For nor Name should be changed.
				// ForId should be set
				Id:   1,
				Name: "some_name",
				For:  fieldName,
			},
			&config.ReportDefinition_AggregateDefinition{
				// Name should be copied to For
				// ForId should be set
				Id:   2,
				Name: fieldName,
			},
			&config.ReportDefinition_AggregateDefinition{
				// For should be copied to Name
				// ForId should be set
				Id:  3,
				For: fieldName,
			},
			&config.ReportDefinition_AggregateDefinition{
				// ForId should remain unset
				Id: 4,
			},
			&config.ReportDefinition_AggregateDefinition{
				// ForId should remain unset
				Id:  5,
				For: "unknown_field",
			},
		},
	}

	id := uint32(75)
	m := &config.MetricDefinition{
		StructFields: []*config.MetricDefinition_StructField{
			&config.MetricDefinition_StructField{
				Name: fieldName,
				Id:   id,
			},
		},

		Reports: []*config.ReportDefinition{r},
	}

	expandDefaultsForStructMetric(m)

	// For and Name were set. Neither should be changed and ForId should be set.
	aggregate := r.Aggregates[0]
	if aggregate.For != fieldName {
		t.Errorf("For was unexpectedly changed. Expected %v but got %v", fieldName, aggregate.For)
	}
	if aggregate.Name != "some_name" {
		t.Errorf("Name was unexpectedly changed. Expected \"some_name\" but got %v", aggregate.Name)
	}
	if aggregate.ForId != id {
		t.Errorf("Expected id %v but got %v", id, aggregate.ForId)
	}

	// Name was set. For should be copied from Name and ForId should be set.
	aggregate = r.Aggregates[1]
	if aggregate.For != fieldName {
		t.Errorf("For was not copied from Name. Expected %v but got %v", fieldName, aggregate.For)
	}
	if aggregate.Name != fieldName {
		t.Errorf("Name was unexpectedly changed. Expected %v but got %v", fieldName, aggregate.Name)
	}
	if aggregate.ForId != id {
		t.Errorf("Expected id %v but got %v", id, aggregate.ForId)
	}

	// For was set. Name should be copied from For and ForId should be set.
	aggregate = r.Aggregates[2]
	if aggregate.For != fieldName {
		t.Errorf("For was not copied from Name. Expected %v but got %v", fieldName, aggregate.For)
	}
	if aggregate.Name != fieldName {
		t.Errorf("Name was unexpectedly changed. Expected %v but got %v", fieldName, aggregate.Name)
	}
	if aggregate.ForId != id {
		t.Errorf("Expected id %v but got %v", id, aggregate.ForId)
	}

	// Neither Name not For was set. ForId should remain unset.
	aggregate = r.Aggregates[3]
	if aggregate.ForId != 0 {
		t.Errorf("Expected id to remain unset but got %v", aggregate.ForId)
	}

	// For was set to non-existent field. ForId should remain unset.
	aggregate = r.Aggregates[4]
	if aggregate.ForId != 0 {
		t.Errorf("Expected id to remain unset but got %v", aggregate.ForId)
	}
}

func TestExpandDefaultsForStructMetricStringCandidateFile(t *testing.T) {
	fieldName := "field_name"
	fileNameMetric := "some_file.txt"
	fileNameReport := "some_file_for_report.txt"
	r := &config.ReportDefinition{
		Aggregates: []*config.ReportDefinition_AggregateDefinition{
			// When no string_candidate_file is specified on aggregate, it should be
			// copied from the field.
			&config.ReportDefinition_AggregateDefinition{
				For: fieldName,
			},
			// When a string_candidate_file is specified on the aggregate it should
			// not be changed.
			&config.ReportDefinition_AggregateDefinition{
				For:                 fieldName,
				StringCandidateFile: fileNameReport,
			},
		},
	}

	m := &config.MetricDefinition{
		StructFields: []*config.MetricDefinition_StructField{
			&config.MetricDefinition_StructField{
				Name:                fieldName,
				Id:                  1,
				Type:                config.MetricDefinition_StructField_STRING,
				StringCandidateFile: fileNameMetric,
			},
		},

		Reports: []*config.ReportDefinition{r},
	}

	expandDefaultsForStructMetric(m)

	aggregate := r.Aggregates[0]
	if aggregate.StringCandidateFile != fileNameMetric {
		t.Error("Expected string_candidate_file to have been copied from metric field.")
	}

	aggregate = r.Aggregates[1]
	if aggregate.StringCandidateFile != fileNameReport {
		t.Error("Expected string_candidate_file to not have been copied from metric field.")
	}
}

type projectDefaultsCase struct {
	name           string
	defaults       *config.ProjectDefaults
	metricMeta     *config.MetricDefinition_Metadata
	wantMetricMeta *config.MetricDefinition_Metadata
}

func runProjectDefaultsCases(t *testing.T, tests []projectDefaultsCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := &config.MetricDefinition{
				Id:         1,
				MetricName: "test_metric",
				MetaData:   tc.metricMeta,
			}
			c := ProjectConfigData{
				CustomerName: "fuchsia",
				CustomerId:   1,
				ProjectName:  "local_storage",
				ProjectId:    1,
				ProjectConfigFile: &config.ProjectConfigFile{
					ProjectDefaults:   tc.defaults,
					MetricDefinitions: []*config.MetricDefinition{m},
				},
			}
			ExpandDefaults([]ProjectConfigData{c})
			if diff := cmp.Diff(tc.wantMetricMeta, m.MetaData, cmp.Comparer(proto.Equal)); diff != "" {
				t.Errorf("ExpandDefaults() for %q: metric.MetaData diff (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

// Valid metrics, which always set their own max_release_stage: they inherit
// the file's expiration_date unless they set their own, and turn on
// also_log_locally when the file does.
func TestExpandDefaultsProjectDefaults(t *testing.T) {
	runProjectDefaultsCases(t, []projectDefaultsCase{
		{
			name:     "metric_keeps_own_max_release_stage_and_inherits_expiration_date",
			defaults: &config.ProjectDefaults{ExpirationDate: "2026/05/04"},
			metricMeta: &config.MetricDefinition_Metadata{
				MaxReleaseStage: config.ReleaseStage_DEBUG,
				AlsoLogLocally:  true,
			},
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_DEBUG,
				AlsoLogLocally:  true,
			},
		},
		{
			name:     "metric_overrides_expiration_date",
			defaults: &config.ProjectDefaults{ExpirationDate: "2026/05/04"},
			metricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2027/01/01",
				MaxReleaseStage: config.ReleaseStage_GA,
			},
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2027/01/01",
				MaxReleaseStage: config.ReleaseStage_GA,
			},
		},
		{
			name:     "file_also_log_locally_turns_on_every_metric",
			defaults: &config.ProjectDefaults{AlsoLogLocally: true},
			metricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_GA,
			},
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_GA,
				AlsoLogLocally:  true,
			},
		},
		{
			name: "file_expiration_date_and_also_log_locally_both_apply",
			defaults: &config.ProjectDefaults{
				ExpirationDate: "2026/05/04",
				AlsoLogLocally: true,
			},
			metricMeta: &config.MetricDefinition_Metadata{
				MaxReleaseStage: config.ReleaseStage_GA,
			},
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_GA,
				AlsoLogLocally:  true,
			},
		},
		{
			name: "metric_inherits_max_release_stage_when_de_identification_only_project_and_metadata_nil",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			metricMeta: nil,
			wantMetricMeta: &config.MetricDefinition_Metadata{
				MaxReleaseStage: config.ReleaseStage_GA,
			},
		},
		{
			name: "metric_overrides_max_release_stage",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			metricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_DOGFOOD,
			},
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate:  "2026/05/04",
				MaxReleaseStage: config.ReleaseStage_DOGFOOD,
			},
		},
		{
			name: "max_release_stage_without_de_identification_only_project_not_expanded",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					MaxReleaseStage: config.ReleaseStage_GA,
				},
			},
			metricMeta:     nil,
			wantMetricMeta: nil,
		},
	})
}

func TestExpandDefaultsDeIdentificationOnlyProject(t *testing.T) {
	deidentOnly := func() *config.ProjectDefaults {
		return &config.ProjectDefaults{
			DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
				DeIdentificationOnlyProject: true,
			},
		}
	}
	tests := []struct {
		name     string
		defaults *config.ProjectDefaults
		report   *config.ReportDefinition
		want     config.ReportDefinition_PrivacyMechanism
	}{
		{
			name:     "de_identification_only_project_fills_de_identification",
			defaults: deidentOnly(),
			report:   &config.ReportDefinition{},
			want:     config.ReportDefinition_DE_IDENTIFICATION,
		},
		{
			name:     "shuffled_dp_takes_precedence_over_de_identification_only_project",
			defaults: deidentOnly(),
			report: &config.ReportDefinition{
				PrivacyConfig: &config.ReportDefinition_ShuffledDp{
					ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
						ReportingThreshold: 10000,
					},
				},
			},
			want: config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
		},
		{
			name:     "explicit_mechanism_not_overridden",
			defaults: deidentOnly(),
			report: &config.ReportDefinition{
				PrivacyMechanism: config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
			},
			want: config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := ProjectConfigData{
				CustomerName: "fuchsia",
				CustomerId:   1,
				ProjectName:  "local_storage",
				ProjectId:    1,
				ProjectConfigFile: &config.ProjectConfigFile{
					ProjectDefaults: tc.defaults,
					MetricDefinitions: []*config.MetricDefinition{
						{
							Id:         1,
							MetricName: "test_metric",
							Reports:    []*config.ReportDefinition{tc.report},
						},
					},
				},
			}
			ExpandDefaults([]ProjectConfigData{c})
			if got := tc.report.PrivacyMechanism; got != tc.want {
				t.Errorf("ExpandDefaults() for %q: PrivacyMechanism = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

// Metrics the validator rejects because meta_data is missing or has no
// max_release_stage: the parser only copies the file's defaults, so the
// validator still reports the error.
func TestExpandDefaultsLeavesInvalidMetaDataForValidator(t *testing.T) {
	runProjectDefaultsCases(t, []projectDefaultsCase{
		{
			name:       "metric_without_meta_data_gets_only_expiration_date",
			defaults:   &config.ProjectDefaults{ExpirationDate: "2026/05/04"},
			metricMeta: nil,
			wantMetricMeta: &config.MetricDefinition_Metadata{
				ExpirationDate: "2026/05/04",
			},
		},
		{
			name:       "metric_without_meta_data_gets_only_also_log_locally",
			defaults:   &config.ProjectDefaults{AlsoLogLocally: true},
			metricMeta: nil,
			wantMetricMeta: &config.MetricDefinition_Metadata{
				AlsoLogLocally: true,
			},
		},
		{
			name:           "no_project_defaults_leaves_nil_metric_metadata_for_validator_error",
			defaults:       nil,
			metricMeta:     nil,
			wantMetricMeta: nil,
		},
	})
}

// A file that uses project_defaults compiles to the same registry as the same
// file with each value written on every metric.
func TestProjectDefaultsCompileLikeExplicitValues(t *testing.T) {
	withDefaults := `
project_defaults:
  expiration_date: "2026/05/04"
  de_identified_only_config:
    de_identification_only_project: true
    max_release_stage: GA
metric_definitions:
- id: 1
  metric_name: inherits
  metric_type: OCCURRENCE
  reports:
  - id: 1
    report_name: r1
- id: 2
  metric_name: overrides
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: DEBUG
    expiration_date: "2026/01/01"
  reports:
  - id: 1
    report_name: r2
    privacy_mechanism: DE_IDENTIFICATION
`
	explicit := `
metric_definitions:
- id: 1
  metric_name: inherits
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
    expiration_date: "2026/05/04"
  reports:
  - id: 1
    report_name: r1
    privacy_mechanism: DE_IDENTIFICATION
- id: 2
  metric_name: overrides
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: DEBUG
    expiration_date: "2026/01/01"
  reports:
  - id: 1
    report_name: r2
    privacy_mechanism: DE_IDENTIFICATION
`
	compile := func(y string) *config.CobaltRegistry {
		t.Helper()
		c := ProjectConfigData{
			CustomerName: "fuchsia",
			CustomerId:   1,
			ProjectName:  "local_storage",
			ProjectId:    10,
		}
		if err := parseProjectConfigData(y, &c); err != nil {
			t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
		}
		configs := []ProjectConfigData{c}
		ExpandDefaults(configs)
		reg := MergeConfigs(configs)
		return &reg
	}
	got, want := compile(withDefaults), compile(explicit)
	// Comparing the text form gives a readable diff without protocmp, which
	// isn't available in this build.
	if diff := cmp.Diff(prototext.Format(want), prototext.Format(got)); diff != "" {
		t.Errorf("ExpandDefaults() then MergeConfigs() with project_defaults differs from explicit values (-want +got):\n%s", diff)
	}
}

type reportMaxReleaseStageCase struct {
	name       string
	defaults   *config.ProjectDefaults
	metricMeta *config.MetricDefinition_Metadata
	report     *config.ReportDefinition
	preset     bool
	want       config.ReleaseStage
}

func runReportMaxReleaseStageCases(t *testing.T, tests []reportMaxReleaseStageCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var presetReports map[ReportKey]bool
			if tc.preset {
				presetReports = map[ReportKey]bool{{MetricId: 1, ReportId: tc.report.Id}: true}
			}
			c := ProjectConfigData{
				CustomerName:         "fuchsia",
				CustomerId:           1,
				ProjectName:          "local_storage",
				ProjectId:            1,
				PrivacyPresetReports: presetReports,
				ProjectConfigFile: &config.ProjectConfigFile{
					ProjectDefaults: tc.defaults,
					MetricDefinitions: []*config.MetricDefinition{
						{
							Id:         1,
							MetricName: "test_metric",
							MetaData:   tc.metricMeta,
							Reports:    []*config.ReportDefinition{tc.report},
						},
					},
				},
			}
			ExpandDefaults([]ProjectConfigData{c})
			if got := tc.report.MaxReleaseStage; got != tc.want {
				t.Errorf("ExpandDefaults() for %q: report.MaxReleaseStage = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

// Redundant report max_release_stage values matching the parent metric are
// cleared to RELEASE_STAGE_NOT_SET, while narrower overrides are preserved.
func TestExpandDefaultsStripsRedundantReportMaxReleaseStage(t *testing.T) {
	runReportMaxReleaseStageCases(t, []reportMaxReleaseStageCase{
		{
			name:       "clears_matching_explicit_metric_stage",
			metricMeta: &config.MetricDefinition_Metadata{MaxReleaseStage: config.ReleaseStage_GA},
			report:     &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_GA},
			want:       config.ReleaseStage_RELEASE_STAGE_NOT_SET,
		},
		{
			name: "clears_matching_project_defaults_metric_stage",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			report: &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_GA},
			want:   config.ReleaseStage_RELEASE_STAGE_NOT_SET,
		},
		{
			name:   "clears_matching_privacy_preset_derived_metric_stage",
			report: &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_DOGFOOD},
			preset: true,
			want:   config.ReleaseStage_RELEASE_STAGE_NOT_SET,
		},
		{
			name:       "keeps_unset_report_stage_unset",
			metricMeta: &config.MetricDefinition_Metadata{MaxReleaseStage: config.ReleaseStage_GA},
			report:     &config.ReportDefinition{Id: 1},
			want:       config.ReleaseStage_RELEASE_STAGE_NOT_SET,
		},
		{
			name:       "keeps_narrower_report_stage",
			metricMeta: &config.MetricDefinition_Metadata{MaxReleaseStage: config.ReleaseStage_GA},
			report:     &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_DOGFOOD},
			want:       config.ReleaseStage_DOGFOOD,
		},
	})
}

// Invalid or incomplete max_release_stage combinations are left untouched so
// config_validator can still report them.
func TestExpandDefaultsLeavesInvalidReportMaxReleaseStageForValidator(t *testing.T) {
	runReportMaxReleaseStageCases(t, []reportMaxReleaseStageCase{
		{
			name:       "leaves_wider_report_stage_for_validator",
			metricMeta: &config.MetricDefinition_Metadata{MaxReleaseStage: config.ReleaseStage_DOGFOOD},
			report:     &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_GA},
			want:       config.ReleaseStage_GA,
		},
		{
			name:       "leaves_report_stage_when_metric_stage_unset",
			metricMeta: &config.MetricDefinition_Metadata{},
			report:     &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_GA},
			want:       config.ReleaseStage_GA,
		},
		{
			name:   "leaves_report_stage_when_metric_metadata_nil",
			report: &config.ReportDefinition{Id: 1, MaxReleaseStage: config.ReleaseStage_GA},
			want:   config.ReleaseStage_GA,
		},
	})
}

// Migrating a metric whose reports omitted max_release_stage to privacy_presets
// produces the exact same compiled CobaltRegistry proto.
func TestExpandDefaultsPrivacyPresetMatchesOmittedReportStage(t *testing.T) {
	withPresets := `
privacy_presets:
  ga_dp:
    max_release_stage: GA
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000}
  dogfood_dp:
    max_release_stage: DOGFOOD
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000}
metric_definitions:
- id: 1
  metric_name: m1
  metric_type: OCCURRENCE
  reports:
  - id: 1
    report_name: ga_rep
    privacy_preset: ga_dp
    shuffled_dp: {poisson_mean: 0.0015}
    num_index_points: 1
  - id: 2
    report_name: dogfood_rep
    privacy_preset: dogfood_dp
    shuffled_dp: {poisson_mean: 0.0015}
    num_index_points: 1
`
	explicitOmitted := `
metric_definitions:
- id: 1
  metric_name: m1
  metric_type: OCCURRENCE
  meta_data:
    max_release_stage: GA
  reports:
  - id: 1
    report_name: ga_rep
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000000, poisson_mean: 0.0015}
    num_index_points: 1
  - id: 2
    report_name: dogfood_rep
    max_release_stage: DOGFOOD
    privacy_mechanism: SHUFFLED_DIFFERENTIAL_PRIVACY
    shuffled_dp: {epsilon: 1.0986, delta: 1e-3, reporting_threshold: 1000, poisson_mean: 0.0015}
    num_index_points: 1
`
	compile := func(y string) *config.CobaltRegistry {
		t.Helper()
		c := ProjectConfigData{CustomerName: "fuchsia", CustomerId: 1, ProjectName: "test_app", ProjectId: 10}
		if err := parseProjectConfigData(y, &c); err != nil {
			t.Fatalf("parseProjectConfigData() unexpected error: %v", err)
		}
		configs := []ProjectConfigData{c}
		ExpandDefaults(configs)
		reg := MergeConfigs(configs)
		return &reg
	}
	got, want := compile(withPresets), compile(explicitOmitted)
	if !proto.Equal(want, got) {
		t.Errorf("privacy_presets compiled registry differs from explicit YAML omitting matching report stage:\nwant:\n%s\ngot:\n%s", prototext.Format(want), prototext.Format(got))
	}
}
