package config_parser

import (
	"config"
)

func ExpandDefaults(configs []ProjectConfig) {
	for _, c := range configs {
		expandDefaultsForConfig(&c)
	}
}

func expandDefaultsForConfig(c *ProjectConfig) {
	for _, metric := range c.ProjectConfig.MetricDefinitions {
		if !Cobalt11MetricTypesSet[metric.MetricType] {
			continue
		}
		for _, report := range metric.Reports {
			if !Cobalt11ReportTypesSet[report.ReportType] {
				continue
			}

			expandDefaultsForCobalt11Report(report)
		}
	}
}

func expandDefaultsForCobalt11Report(report *config.ReportDefinition) {
	if report.LocalAggregationProcedure == config.ReportDefinition_SELECT_FIRST && report.EventVectorBufferMax == 0 {
		report.EventVectorBufferMax = 1
	}
}
