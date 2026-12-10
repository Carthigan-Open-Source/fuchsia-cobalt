package config_validator

import (
	"config"
	"config_parser"
	"fmt"
	"github.com/google/go-cmp/cmp"
	"strings"
	"testing"
	"time"
)

func TestEmptyValidationErrors(t *testing.T) {
	if newValidationErrors("err").err() != nil {
		t.Errorf("Empty validation errors .err() should return nil")
	}
}

func TestValidationErrorsNil(t *testing.T) {
	errs := newValidationErrors("err")
	errs.addError("test", nil)
	if errs.err() != nil {
		t.Errorf("Validation errors to which only nil has been added .err() should return nil")
	}
}

func TestSingleValidationErrors(t *testing.T) {
	errs := newValidationErrors("err")
	errs.addError("an", fmt.Errorf("error"))
	expectedError := "err `an`: error"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestSingleValidationErrorf(t *testing.T) {
	errs := newValidationErrors("err")
	errs.addErrorf("an", "error: %v", 1)
	expectedError := "err `an`: error: 1"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestMultipleValidationErrors(t *testing.T) {
	errs := newValidationErrors("err")
	errs.addError("an", fmt.Errorf("error"))
	errs.addError("another", fmt.Errorf("error"))
	expectedError := "err `an`: error\nerr `another`: error"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestNestedValidationErrors(t *testing.T) {
	innerErr := newValidationErrors("inner")
	innerErr.addError("an", fmt.Errorf("error"))
	errs := newValidationErrors("err")
	errs.addError("nested", innerErr.err())
	expectedError := "err `nested`:\n  inner `an`: error"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestMultipleNestedValidationErrors(t *testing.T) {
	innerErr := newValidationErrors("inner")
	innerErr.addError("an", fmt.Errorf("error"))
	errs := newValidationErrors("err")
	errs.addError("nested2", innerErr.err())
	errs.addError("nested1", innerErr.err())
	expectedError := "err `nested1`:\n  inner `an`: error\nerr `nested2`:\n  inner `an`: error"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestMultipleErrorsForLevel(t *testing.T) {
	errs := newValidationErrors("err")
	errs.addError("an", fmt.Errorf("error"))
	errs.addError("an", fmt.Errorf("error"))
	expectedError := "err `an`:\n  error\n  error"
	if diff := cmp.Diff(errs.err().Error(), expectedError); diff != "" {
		t.Errorf("Output error does not match expected error: %s", diff)
	}
}

func TestValidateProjectConfigDatasWithDeletedCustomerIds(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project3",
			ProjectId:         3,
			Contact:           "project3@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project4",
			ProjectId:         4,
			Contact:           "project4@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
		{
			CustomerId:        1,
			IsDeletedCustomer: true,
		},
		{
			CustomerId:        2,
			IsDeletedCustomer: true,
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err != nil {
		t.Errorf("Validation incorrectly rejected deleted customer IDs: %v", err)
	}
}

func TestValidateProjectConfigDatasWithReusedDeletedCustomerIds(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project3",
			ProjectId:         3,
			Contact:           "project3@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project4",
			ProjectId:         4,
			Contact:           "project4@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
		{
			CustomerId:        1,
			IsDeletedCustomer: true,
		},
		{
			CustomerId:        5,
			IsDeletedCustomer: true,
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for reusing deleted customer IDs")
	}
}

func TestValidateProjectConfigDatasCustomerExperimentNamespaces(t *testing.T) {
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:                  "cobalt_internal",
			CustomerId:                    2147483647,
			ProjectName:                   "project3",
			ProjectId:                     3,
			Contact:                       "project3@customer5.com",
			CustomerExperimentsNamespaces: []interface{}{"customer_experiment_namespace"},
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for experiments in internal customers")
	}
}

func TestValidateProjectConfigDatasProjectExperimentNamespaces(t *testing.T) {
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:                 "cobalt_internal",
			CustomerId:                   2147483647,
			ProjectName:                  "project3",
			ProjectId:                    3,
			Contact:                      "project3@customer5.com",
			ProjectExperimentsNamespaces: []interface{}{"customer_experiment_namespace"},
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for experiments in internal projects")
	}
}

func TestValidateProjectConfigDatasSuccessWithCustomerExperimentNamespaces(t *testing.T) {
	*validateExperimentNamespaces = true
	m := makeSomeValidMetric()
	r := makeValidReport()
	r.SystemProfileField = []config.SystemProfileField{config.SystemProfileField_EXPERIMENT_IDS}
	r.ExperimentId = []int64{1}
	m.Reports = []*config.ReportDefinition{r}
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:                  "customer5",
			CustomerId:                    5,
			ProjectName:                   "project4",
			ProjectId:                     4,
			Contact:                       "project4@customer5.com",
			ProjectConfigFile:             &projectConfigFile,
			CustomerExperimentsNamespaces: []interface{}{"customer_experiment_namespace"},
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err != nil {
		t.Errorf("Validation incorrectly rejected report with customer experiment namespaces set")
	}
}

func TestValidateProjectConfigDatasSuccessWithProjectExperimentNamespaces(t *testing.T) {
	*validateExperimentNamespaces = true
	m := makeSomeValidMetric()
	r := makeValidReport()
	r.SystemProfileField = []config.SystemProfileField{config.SystemProfileField_EXPERIMENT_IDS}
	r.ExperimentId = []int64{1}
	m.Reports = []*config.ReportDefinition{r}
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:                 "customer5",
			CustomerId:                   5,
			ProjectName:                  "project4",
			ProjectId:                    4,
			Contact:                      "project4@customer5.com",
			ProjectConfigFile:            &projectConfigFile,
			ProjectExperimentsNamespaces: []interface{}{"project_experiment_namespace"},
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err != nil {
		t.Errorf("Validation incorrectly rejected report with project experiment namespaces set")
	}
}

func TestValidateProjectConfigDatasMissingExperimentNamespaces(t *testing.T) {
	*validateExperimentNamespaces = true
	m := makeSomeValidMetric()
	r := makeValidReport()
	r.SystemProfileField = []config.SystemProfileField{config.SystemProfileField_EXPERIMENT_IDS}
	r.ExperimentId = []int64{1}
	m.Reports = []*config.ReportDefinition{r}
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project4",
			ProjectId:         4,
			Contact:           "project4@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for experiment report with no experiment namespaces set")
	}
}

func TestValidateProjectConfigDatasDeletedProject(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project3",
			ProjectId:         3,
			Contact:           "project3@customer5.com",
			DeletedProjectIds: []uint32{4, 5},
			ProjectConfigFile: &projectConfigFile,
		},
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project4",
			ProjectId:         4,
			Contact:           "project4@customer5.com",
			DeletedProjectIds: []uint32{4, 5},
			ProjectConfigFile: &projectConfigFile,
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for reusing deleted project ID")
	}
}

func TestValidateProjectConfigDatasDeletedMetric(t *testing.T) {
	m1 := makeValidMetricWithMultipleValidReports()
	m2 := makeSomeValidMetric()
	m2.Id = 2
	projectConfigFile := config.ProjectConfigFile{
		MetricDefinitions: []*config.MetricDefinition{m1, m2},
		DeletedMetricIds:  []uint32{2},
	}
	configs := []config_parser.ProjectConfigData{
		{
			CustomerName:      "customer5",
			CustomerId:        5,
			ProjectName:       "project3",
			ProjectId:         3,
			Contact:           "project3@customer5.com",
			ProjectConfigFile: &projectConfigFile,
		},
	}
	err := ValidateProjectConfigDatas(configs)
	if err == nil {
		t.Errorf("Validation did not catch expected error for reusing deleted metric ID")
	}
}

func projectDefaultsTestConfigs(defaults *config.ProjectDefaults, m *config.MetricDefinition) []config_parser.ProjectConfigData {
	return []config_parser.ProjectConfigData{
		{
			CustomerName: "customer5",
			CustomerId:   5,
			ProjectName:  "project3",
			ProjectId:    3,
			Contact:      "project3@customer5.com",
			ProjectConfigFile: &config.ProjectConfigFile{
				ProjectDefaults:   defaults,
				MetricDefinitions: []*config.MetricDefinition{m},
			},
		},
	}
}

// A metric that leaves out expiration_date passes once it inherits a valid
// date from project_defaults.
func TestValidateProjectConfigDatasProjectDefaultsExpirationDate(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	m.MetaData.ExpirationDate = ""
	date := time.Now().UTC().AddDate(0, 6, 0).Format(dateFormat)
	configs := projectDefaultsTestConfigs(&config.ProjectDefaults{ExpirationDate: date}, m)
	config_parser.ExpandDefaults(configs)
	if err := ValidateProjectConfigDatas(configs); err != nil {
		t.Fatalf("ValidateProjectConfigDatas() unexpected error: %v", err)
	}
	if got := m.GetMetaData().GetExpirationDate(); got != date {
		t.Errorf("ExpandDefaults() metric ExpirationDate = %q, want %q from project_defaults", got, date)
	}
}

// project_defaults turns on also_log_locally without an expiration_date when
// every metric sets its own date.
func TestValidateProjectConfigDatasProjectDefaultsAlsoLogLocallyOnly(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	configs := projectDefaultsTestConfigs(&config.ProjectDefaults{AlsoLogLocally: true}, m)
	config_parser.ExpandDefaults(configs)
	if err := ValidateProjectConfigDatas(configs); err != nil {
		t.Fatalf("ValidateProjectConfigDatas() unexpected error: %v", err)
	}
	if !m.GetMetaData().GetAlsoLogLocally() {
		t.Errorf("ExpandDefaults() metric AlsoLogLocally = false, want true from project_defaults")
	}
}

// project_defaults may set only system_profile_preset. The parser has already copied
// the profile onto the reports, so the validator only checks that the block
// isn't empty.
func TestValidateProjectConfigDatasProjectDefaultsSystemProfilePresetOnly(t *testing.T) {
	m := makeValidMetricWithMultipleValidReports()
	configs := projectDefaultsTestConfigs(&config.ProjectDefaults{SystemProfilePreset: "device"}, m)
	config_parser.ExpandDefaults(configs)
	if err := ValidateProjectConfigDatas(configs); err != nil {
		t.Fatalf("ValidateProjectConfigDatas(project_defaults with only system_profile_preset) unexpected error: %v", err)
	}
}

// A pure DE_IDENTIFICATION project without privacy_presets may use
// project_defaults.de_identified_only_config to default privacy_mechanism and
// optionally max_release_stage.
func TestValidateProjectConfigDatasProjectDefaultsDeIdentificationOnlyProject(t *testing.T) {
	tests := []struct {
		name             string
		defaults         *config.ProjectDefaults
		clearMetricStage bool
		wantStage        config.ReleaseStage
	}{
		{
			name: "mechanism_default_only",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
				},
			},
			clearMetricStage: false,
			wantStage:        config.ReleaseStage_DEBUG,
		},
		{
			name: "mechanism_and_max_release_stage_default",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			clearMetricStage: true,
			wantStage:        config.ReleaseStage_GA,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := makeValidMetricWithMultipleValidReports()
			if tc.clearMetricStage {
				m.MetaData.MaxReleaseStage = config.ReleaseStage_RELEASE_STAGE_NOT_SET
			}
			for _, r := range m.Reports {
				r.PrivacyMechanism = config.ReportDefinition_PRIVACY_MECHANISM_UNSPECIFIED
			}
			configs := projectDefaultsTestConfigs(tc.defaults, m)
			config_parser.ExpandDefaults(configs)
			if err := ValidateProjectConfigDatas(configs); err != nil {
				t.Fatalf("ValidateProjectConfigDatas(%s) unexpected error: %v", tc.name, err)
			}
			if got := m.MetaData.MaxReleaseStage; got != tc.wantStage {
				t.Errorf("metric MaxReleaseStage = %v, want %v", got, tc.wantStage)
			}
			for _, r := range m.Reports {
				if got := r.PrivacyMechanism; got != config.ReportDefinition_DE_IDENTIFICATION {
					t.Errorf("report %q PrivacyMechanism = %v, want DE_IDENTIFICATION", r.ReportName, got)
				}
			}
		})
	}
}

func makeValidDPReport(id uint32, name string, stage config.ReleaseStage) *config.ReportDefinition {
	r := makeValidReportWithNameAndType(name, config.ReportDefinition_UNIQUE_DEVICE_COUNTS)
	r.Id = id
	r.MaxReleaseStage = stage
	r.LocalAggregationPeriod = config.WindowSize_WINDOW_1_DAY
	r.LocalAggregationProcedure = config.ReportDefinition_AT_LEAST_ONCE
	r.SystemProfileSelection = config.SystemProfileSelectionPolicy_SELECT_LAST
	r.PrivacyMechanism = config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY
	r.NumIndexPoints = 1
	r.ReportingThreshold = 10000
	r.PrivacyConfig = &config.ReportDefinition_ShuffledDp{
		ShuffledDp: &config.ReportDefinition_ShuffledDifferentialPrivacyConfig{
			Epsilon:                           1.0,
			Delta:                             1e-3,
			ReportingThreshold:                10000,
			PoissonMean:                       0.01,
			DevicePrivacyDependencySet:        config.ReportDefinition_ShuffledDifferentialPrivacyConfig_V1,
			SkipPoissonMeanValidationTestOnly: true,
		},
	}
	return r
}

func TestValidateProjectConfigDatasDeIdentificationOnlyProjectGuardErrors(t *testing.T) {
	tests := []struct {
		name               string
		defaults           *config.ProjectDefaults
		reports            func() []*config.ReportDefinition
		hasPrivacyPresets  bool
		hasNonDeIdentParse bool
		wantSubstr         string
	}{
		{
			name: "empty_de_identified_only_config_rejected",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{},
			},
			reports:    func() []*config.ReportDefinition { return []*config.ReportDefinition{makeValidReport()} },
			wantSubstr: "project_defaults.de_identified_only_config: de_identification_only_project must be true",
		},
		{
			name: "max_release_stage_without_de_identification_only_project_rejected",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					MaxReleaseStage: config.ReleaseStage_GA,
				},
			},
			reports:    func() []*config.ReportDefinition { return []*config.ReportDefinition{makeValidReport()} },
			wantSubstr: "project_defaults.de_identified_only_config: de_identification_only_project must be true",
		},
		{
			name: "unknown_max_release_stage_rejected",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage(999),
				},
			},
			reports:    func() []*config.ReportDefinition { return []*config.ReportDefinition{makeValidReport()} },
			wantSubstr: "project_defaults.de_identified_only_config: unknown max_release_stage 999",
		},
		{
			name: "rejected_when_file_defines_privacy_presets",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			reports:           func() []*config.ReportDefinition { return []*config.ReportDefinition{makeValidReport()} },
			hasPrivacyPresets: true,
			wantSubstr:        "project_defaults.de_identified_only_config: may not be used in a project that defines privacy_presets",
		},
		{
			name: "rejected_when_file_has_dp_report",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			reports: func() []*config.ReportDefinition {
				return []*config.ReportDefinition{makeValidDPReport(1, "dp_rep", config.ReleaseStage_GA)}
			},
			wantSubstr: "project_defaults.de_identified_only_config: may not be set in a project that has non-DE_IDENTIFICATION reports",
		},
		{
			name: "rejected_when_file_has_future_non_deident_mechanism",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
				},
			},
			reports: func() []*config.ReportDefinition {
				r := makeValidReport()
				r.PrivacyMechanism = config.ReportDefinition_PrivacyMechanism(99)
				return []*config.ReportDefinition{r}
			},
			wantSubstr: "project_defaults.de_identified_only_config: may not be set in a project that has non-DE_IDENTIFICATION reports",
		},
		{
			name: "rejected_when_dp_report_was_excluded_at_parse_time",
			defaults: &config.ProjectDefaults{
				DeIdentifiedOnlyConfig: &config.DeIdentifiedOnlyConfig{
					DeIdentificationOnlyProject: true,
					MaxReleaseStage:             config.ReleaseStage_GA,
				},
			},
			reports:            func() []*config.ReportDefinition { return []*config.ReportDefinition{makeValidReport()} },
			hasNonDeIdentParse: true,
			wantSubstr:         "project_defaults.de_identified_only_config: may not be set in a project that has non-DE_IDENTIFICATION reports",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := makeSomeValidMetric()
			m.Reports = tc.reports()
			configs := projectDefaultsTestConfigs(tc.defaults, m)
			configs[0].HasPrivacyPresets = tc.hasPrivacyPresets
			configs[0].HasNonDeIdentificationReport = tc.hasNonDeIdentParse
			config_parser.ExpandDefaults(configs)
			err := ValidateProjectConfigDatas(configs)
			if err == nil || !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("ValidateProjectConfigDatas(%s) = %v, want error containing %q", tc.name, err, tc.wantSubstr)
			}
		})
	}
}

func TestValidateProjectConfigDatasProjectDefaultsErrors(t *testing.T) {
	tests := []struct {
		name     string
		defaults *config.ProjectDefaults
		// clearMetaData removes the metric's meta_data before ExpandDefaults.
		clearMetaData bool
		wantSubstrs   []string
		// wantAbsent lists text the error must not contain.
		wantAbsent []string
	}{
		{
			name:        "invalid_expiration_date_format_even_when_uninherited",
			defaults:    &config.ProjectDefaults{ExpirationDate: "2026-05-04"},
			wantSubstrs: []string{"customer5/project3", "project_defaults: expiration_date (2026-05-04) field is invalid, it must use the yyyy/mm/dd format"},
		},
		{
			name:        "expiration_date_over_one_year_away_even_when_uninherited",
			defaults:    &config.ProjectDefaults{ExpirationDate: time.Now().UTC().AddDate(1, 0, 2).Format(dateFormat)},
			wantSubstrs: []string{"customer5/project3", "project_defaults: expiration_date must be no later than"},
		},
		{
			name:        "empty_project_defaults",
			defaults:    &config.ProjectDefaults{},
			wantSubstrs: []string{"customer5/project3", "project_defaults: set expiration_date, also_log_locally: true, system_profile_preset, or de_identified_only_config"},
		},
		{
			name:          "metric_without_meta_data_still_needs_max_release_stage",
			defaults:      &config.ProjectDefaults{ExpirationDate: time.Now().UTC().AddDate(0, 6, 0).Format(dateFormat)},
			clearMetaData: true,
			wantSubstrs:   []string{"customer5/project3", "max_release_stage is required"},
			// The inherited date must fill in expiration_date.
			wantAbsent: []string{"expiration_date field is required"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := makeValidMetricWithMultipleValidReports()
			if tc.clearMetaData {
				m.MetaData = nil
			}
			configs := projectDefaultsTestConfigs(tc.defaults, m)
			config_parser.ExpandDefaults(configs)
			err := ValidateProjectConfigDatas(configs)
			if err == nil {
				t.Fatalf("ValidateProjectConfigDatas() for %q = nil, want error containing %v", tc.name, tc.wantSubstrs)
			}
			for _, sub := range tc.wantSubstrs {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("ValidateProjectConfigDatas() for %q: error = %q, missing substring %q", tc.name, err.Error(), sub)
				}
			}
			for _, sub := range tc.wantAbsent {
				if strings.Contains(err.Error(), sub) {
					t.Errorf("ValidateProjectConfigDatas() for %q: error = %q, want no %q", tc.name, err.Error(), sub)
				}
			}
		})
	}
}
