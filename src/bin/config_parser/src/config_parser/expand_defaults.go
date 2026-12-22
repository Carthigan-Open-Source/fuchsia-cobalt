package config_parser

import (
	"config"
)

func ExpandDefaults(configs []ProjectConfigData) {
	for i := range configs {
		if !configs[i].IsDeletedCustomer {
			expandDefaultsForConfig(&configs[i])
		}
	}
}

func expandDefaultsForConfig(c *ProjectConfigData) {
	defaults := c.ProjectConfigFile.GetProjectDefaults()
	for _, metric := range c.ProjectConfigFile.MetricDefinitions {
		expandDefaultsForMetric(metric, defaults)
		deriveMetricMaxReleaseStageFromPrivacyPresets(metric, c.PrivacyPresetReports)
		if metric.MetricType == config.MetricDefinition_STRUCT {
			expandDefaultsForStructMetric(metric)
		}
		for _, report := range metric.Reports {
			expandDefaultsForReport(report)
			if report.MaxReleaseStage != config.ReleaseStage_RELEASE_STAGE_NOT_SET &&
				report.MaxReleaseStage == metric.GetMetaData().GetMaxReleaseStage() {
				report.MaxReleaseStage = config.ReleaseStage_RELEASE_STAGE_NOT_SET
			}
			if defaults.GetDeIdentifiedOnlyConfig().GetDeIdentificationOnlyProject() &&
				report.PrivacyMechanism == config.ReportDefinition_PRIVACY_MECHANISM_UNSPECIFIED &&
				report.PrivacyConfig == nil {
				report.PrivacyMechanism = config.ReportDefinition_DE_IDENTIFICATION
			}
		}
	}
}

// deriveMetricMaxReleaseStageFromPrivacyPresets sets metric.MetaData.MaxReleaseStage
// to the highest report.MaxReleaseStage when the metric left max_release_stage
// unset and every one of its reports came from a privacy_preset.
func deriveMetricMaxReleaseStageFromPrivacyPresets(metric *config.MetricDefinition, presetReports map[ReportKey]bool) {
	if len(metric.Reports) == 0 || metric.GetMetaData().GetMaxReleaseStage() != config.ReleaseStage_RELEASE_STAGE_NOT_SET {
		return
	}
	var maxStage config.ReleaseStage
	for _, r := range metric.Reports {
		if !presetReports[ReportKey{MetricId: metric.Id, ReportId: r.Id}] ||
			r.MaxReleaseStage == config.ReleaseStage_RELEASE_STAGE_NOT_SET {
			return
		}
		if r.MaxReleaseStage > maxStage {
			maxStage = r.MaxReleaseStage
		}
	}
	if maxStage != config.ReleaseStage_RELEASE_STAGE_NOT_SET {
		if metric.MetaData == nil {
			metric.MetaData = &config.MetricDefinition_Metadata{}
		}
		metric.MetaData.MaxReleaseStage = maxStage
	}
}

// expandDefaultsForMetric copies the file's project_defaults onto metric.
func expandDefaultsForMetric(metric *config.MetricDefinition, defaults *config.ProjectDefaults) {
	if defaults.GetExpirationDate() != "" {
		if metric.MetaData == nil {
			metric.MetaData = &config.MetricDefinition_Metadata{}
		}
		if metric.MetaData.ExpirationDate == "" {
			metric.MetaData.ExpirationDate = defaults.ExpirationDate
		}
	}

	if deident := defaults.GetDeIdentifiedOnlyConfig(); deident.GetDeIdentificationOnlyProject() &&
		deident.GetMaxReleaseStage() != config.ReleaseStage_RELEASE_STAGE_NOT_SET {
		if metric.MetaData == nil {
			metric.MetaData = &config.MetricDefinition_Metadata{}
		}
		if metric.MetaData.MaxReleaseStage == config.ReleaseStage_RELEASE_STAGE_NOT_SET {
			metric.MetaData.MaxReleaseStage = deident.MaxReleaseStage
		}
	}

	// also_log_locally is for local development only (config_change_validator
	// rejects committing it), so a file-level true turns it on for every metric
	// in the file. A metric can't turn it back off, because proto3 can't tell an
	// explicit false from an unset field.
	if defaults.GetAlsoLogLocally() {
		if metric.MetaData == nil {
			metric.MetaData = &config.MetricDefinition_Metadata{}
		}
		metric.MetaData.AlsoLogLocally = true
	}
}

var DefaultSystemProfileSelectionPolicy = map[config.ReportDefinition_ReportType]config.SystemProfileSelectionPolicy{
	config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS: config.SystemProfileSelectionPolicy_REPORT_ALL,
	config.ReportDefinition_FLEETWIDE_HISTOGRAMS:        config.SystemProfileSelectionPolicy_REPORT_ALL,
	config.ReportDefinition_FLEETWIDE_MEANS:             config.SystemProfileSelectionPolicy_REPORT_ALL,
	config.ReportDefinition_UNIQUE_DEVICE_NUMERIC_STATS: config.SystemProfileSelectionPolicy_REPORT_ALL,
	config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS:  config.SystemProfileSelectionPolicy_REPORT_ALL,
	config.ReportDefinition_STRING_COUNTS:               config.SystemProfileSelectionPolicy_REPORT_ALL,
}

func expandDefaultsForReport(report *config.ReportDefinition) {
	if report.LocalAggregationProcedure == config.ReportDefinition_SELECT_FIRST && report.EventVectorBufferMax == 0 {
		report.EventVectorBufferMax = 1
	}

	if report.SystemProfileSelection == config.SystemProfileSelectionPolicy_SYSTEM_PROFILE_SELECTION_POLICY_UNSET {
		if def, ok := DefaultSystemProfileSelectionPolicy[report.ReportType]; ok {
			report.SystemProfileSelection = def
		}
	}

	if report.PrivacyMechanism == config.ReportDefinition_PRIVACY_MECHANISM_UNSPECIFIED && report.GetShuffledDp() != nil {
		report.PrivacyMechanism = config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY
	}

	// TODO(https://fxbug.dev/593196576): Once no metrics.yaml writes
	// reporting_threshold both on the report and in shuffled_dp (82 reports do
	// today, all with equal values), make the parser reject a report whose YAML
	// writes both, so authors write it only in shuffled_dp. The check must read
	// the YAML, because after this copy the compiled report always has both.
	// Keep the copy: the registry shipped to devices must still set both fields.
	if sdp := report.GetShuffledDp(); sdp != nil {
		if report.ReportingThreshold == 0 && sdp.ReportingThreshold > 0 {
			report.ReportingThreshold = sdp.ReportingThreshold
		} else if sdp.ReportingThreshold == 0 && report.ReportingThreshold > 0 {
			sdp.ReportingThreshold = report.ReportingThreshold
		}
	}
}

func expandDefaultsForStructMetric(m *config.MetricDefinition) {
	nameToId := map[string]*config.MetricDefinition_StructField{}
	for _, f := range m.StructFields {
		nameToId[f.Name] = f
	}

	for _, r := range m.Reports {
		for _, a := range r.Aggregates {
			// Set Name to For if Name is unspecified.
			if len(a.Name) == 0 {
				a.Name = a.For
			}

			// Set For to Name if For is unspecified.
			if len(a.For) == 0 {
				a.For = a.Name
			}

			// Lookup the field corresponding to the specified For.
			if f, ok := nameToId[a.For]; ok {
				a.ForId = f.Id

				if f.Type == config.MetricDefinition_StructField_STRING && len(a.StringCandidateFile) == 0 {
					a.StringCandidateFile = f.StringCandidateFile
				}
			}
		}
	}
}
