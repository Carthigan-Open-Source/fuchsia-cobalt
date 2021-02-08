// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_validator

import (
	"config"
	"config_parser"
	"fmt"
)

func ValidateProjectConfigs(configs []config_parser.ProjectConfig) error {
	for _, c := range configs {
		if err := validateProjectConfig(&c); err != nil {
			return err
		}
	}

	return nil
}

func validateProjectConfig(c *config_parser.ProjectConfig) (err error) {
	if c.CobaltVersion == config_parser.CobaltVersion0 {
		return fmt.Errorf("Cobalt version 0.1 configs are no longer supported")
	}

	if err = validateConfiguredMetricDefinitions(c.ProjectConfig.MetricDefinitions); err != nil {
		return fmt.Errorf("Error in configuration for project %s: %v", c.ProjectName, err)
	}

	if err = validateReplacementMetricSaturation(c.ProjectConfig.MetricDefinitions); err != nil {
		return fmt.Errorf("Error in configuration for project %s: %v", c.ProjectName, err)
	}
	return nil
}

func validateReplacementMetricSaturation(metrics []*config.MetricDefinition) (err error) {
	hasAnyReplacementMetrics := false
	metricsMissingReplacement := []string{}
	unneededReplacements := []string{}

	for _, m := range metrics {
		if !config_parser.Cobalt11MetricTypesSet[m.MetricType] {
			if m.ReplacementMetricId != 0 || m.NoReplacementMetric != "" {
				hasAnyReplacementMetrics = true
			} else {
				metricsMissingReplacement = append(metricsMissingReplacement, m.MetricName)
			}
		} else {
			if m.ReplacementMetricId != 0 || m.NoReplacementMetric != "" {
				unneededReplacements = append(unneededReplacements, m.MetricName)
			}
		}
	}

	if hasAnyReplacementMetrics && len(metricsMissingReplacement) > 0 {
		return fmt.Errorf("the following metrics do not include replacement_metric_id or no_replacement_metric: %v", metricsMissingReplacement)
	}

	if len(unneededReplacements) > 0 {
		return fmt.Errorf("the following metrics have replacement_metric_id or no_replacement_metric specified, when it is not needed: %v", unneededReplacements)
	}
	return nil
}
