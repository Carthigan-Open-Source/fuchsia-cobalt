// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// This file contains the representation for the configuration of a cobalt
// project (See projectConfig) and a way to parse that configuration information
// from a yaml string.

package config_parser

import (
	"config"
	"fmt"
	"yamlpb"
)

// Represents the configuration of a single project. If `IsDeleted` is true,
// the object represents a deleted customer and only should have a CustomerId
// also be set.
type ProjectConfigData struct {
	CustomerName                  string
	CustomerId                    uint32
	ProjectName                   string
	ProjectId                     uint32
	Contact                       string
	AppPackageIdentifier          string
	CustomerExperimentsNamespaces []interface{}
	ProjectExperimentsNamespaces  []interface{}
	DeletedProjectIds             []uint32
	ProjectConfigFile             *config.ProjectConfigFile
	IsDeletedCustomer             bool
}

// deriveOtherTimeZonePolicies sets time_zone_policy to OTHER_TIME_ZONE on
// metrics that set other_time_zone and leave time_zone_policy out of the YAML.
// After unmarshaling, a missing policy and an explicit UTC look the same (the
// proto3 zero value), so this reads the raw YAML map. parseProjectConfigData
// has already rejected JSON (camelCase) field names, so time_zone_policy is the
// only spelling to look for. It must run right after unmarshaling, while metrics
// still line up one to one with the YAML entries.
func deriveOtherTimeZonePolicies(rawMap map[string]any, metrics []*config.MetricDefinition) {
	rawMetrics, _ := rawMap["metric_definitions"].([]any)
	for i, metric := range metrics {
		if i >= len(rawMetrics) {
			return
		}
		metricMap, _ := rawMetrics[i].(map[string]any)
		if _, explicit := metricMap["time_zone_policy"]; explicit {
			continue
		}
		if metric.TimeZonePolicy == config.MetricDefinition_UTC && metric.OtherTimeZone != "" {
			metric.TimeZonePolicy = config.MetricDefinition_OTHER_TIME_ZONE
		}
	}
}

// Parse the configuration for one project from the yaml string provided into
// the ProjectConfigFile field in ProjectConfigData.
func parseProjectConfigData(y string, c *ProjectConfigData) (err error) {
	c.ProjectConfigFile = &config.ProjectConfigFile{}
	rawMap, err := yamlpb.UnmarshalToMap(y)
	if err != nil {
		return fmt.Errorf("Error while parsing yaml: %v", err)
	}
	if err := yamlpb.RejectJSONFieldNames(rawMap, c.ProjectConfigFile.ProtoReflect().Descriptor()); err != nil {
		return fmt.Errorf("Error while parsing yaml: %v", err)
	}
	if err := yamlpb.UnmarshalMap(rawMap, c.ProjectConfigFile); err != nil {
		return fmt.Errorf("Error while parsing yaml: %v", err)
	}
	deriveOtherTimeZonePolicies(rawMap, c.ProjectConfigFile.MetricDefinitions)

	for _, e := range c.ProjectConfigFile.MetricDefinitions {
		e.CustomerId = c.CustomerId
		e.ProjectId = c.ProjectId
		if e.Id == 0 {
			return fmt.Errorf("Metric named '%v' does not have a metric id specified.", e.MetricName)
		}

		for _, r := range e.Reports {
			if r.Id == 0 {
				return fmt.Errorf("Report named '%v' does not have a report id specified.", r.ReportName)
			}
		}
	}

	return nil
}
