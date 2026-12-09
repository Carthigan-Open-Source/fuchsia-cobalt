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
	"sort"
	"strings"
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

// reportDescriptor describes ReportDefinition, whose fields named blocks such
// as system profile presets and aggregation presets copy onto reports.
var reportDescriptor = (&config.ReportDefinition{}).ProtoReflect().Descriptor()

func cloneJSONValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = cloneJSONValue(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = cloneJSONValue(val)
		}
		return out
	default:
		return v
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func mapEntryLabel(m map[string]any, nameKey string) string {
	if name, ok := m[nameKey].(string); ok && name != "" {
		return name
	}
	if id, ok := m["id"]; ok {
		return fmt.Sprintf("id=%v", id)
	}
	return "<unnamed>"
}

// topLevelRawKeyJSONNames and reportRawKeyJSONNames map the camelCase
// spelling of each key the parser reads and strips before unmarshaling to the
// key itself. These keys aren't proto fields, so yamlpb.RejectJSONFieldNames
// doesn't see them, and a camelCase spelling would otherwise surface as a
// misleading error, such as an unused system profile preset.
var topLevelRawKeyJSONNames = map[string]string{
	"systemProfilePresets": "system_profile_presets",
	"aggregationPresets":   "aggregation_presets",
}

var reportRawKeyJSONNames = map[string]string{
	"systemProfilePreset": "system_profile_preset",
	"aggregationPreset":   "aggregation_preset",
}

// rejectRawKeyJSONNames returns an error if m has a key from jsonNames.
func rejectRawKeyJSONNames(m map[string]any, jsonNames map[string]string) error {
	for _, camel := range sortedKeys(jsonNames) {
		if _, ok := m[camel]; ok {
			return fmt.Errorf("use %q, not %q", jsonNames[camel], camel)
		}
	}
	return nil
}

// rejectRawKeyJSONNamesInFile rejects the camelCase spellings in
// topLevelRawKeyJSONNames at the top of the file and those in
// reportRawKeyJSONNames on every report.
func rejectRawKeyJSONNamesInFile(rawMap map[string]any) error {
	if err := rejectRawKeyJSONNames(rawMap, topLevelRawKeyJSONNames); err != nil {
		return err
	}
	return forEachRawReport(rawMap, func(reportMap map[string]any, metricLabel, reportLabel string) error {
		if err := rejectRawKeyJSONNames(reportMap, reportRawKeyJSONNames); err != nil {
			return fmt.Errorf("metric %q, report %q: %v", metricLabel, reportLabel, err)
		}
		return nil
	})
}

// forEachRawReport calls fn with each report's raw YAML map and the labels of
// the report and its metric, stopping at the first error.
func forEachRawReport(rawMap map[string]any, fn func(reportMap map[string]any, metricLabel, reportLabel string) error) error {
	rawMetrics, _ := rawMap["metric_definitions"].([]any)
	for _, rawMetric := range rawMetrics {
		metricMap, ok := rawMetric.(map[string]any)
		if !ok {
			continue
		}
		metricLabel := mapEntryLabel(metricMap, "metric_name")
		rawReports, _ := metricMap["reports"].([]any)
		for _, rawReport := range rawReports {
			reportMap, ok := rawReport.(map[string]any)
			if !ok {
				continue
			}
			if err := fn(reportMap, metricLabel, mapEntryLabel(reportMap, "report_name")); err != nil {
				return err
			}
		}
	}
	return nil
}

// allowedSystemProfilePresetKeys lists the fields a system profile may set: the
// system profile fields a report collects, and the cookie bucket and
// experiment settings that only make sense together with them.
var allowedSystemProfilePresetKeys = map[string]bool{
	"system_profile_field":         true,
	"num_cookie_buckets":           true,
	"single_experiment_id_per_row": true,
	"experiment_id":                true,
}

// allowedNumCookieBuckets is the only num_cookie_buckets the validator accepts
// on a report that uses cookie buckets.
const allowedNumCookieBuckets = 20

func containsSystemProfileField(fields []config.SystemProfileField, target config.SystemProfileField) bool {
	for _, f := range fields {
		if f == target {
			return true
		}
	}
	return false
}

// checkSystemProfilePreset checks that the fields of one system profile preset fit
// together. fields is the profile's raw YAML map, which tells a written zero
// value from a missing key, and r holds the same fields unmarshaled.
func checkSystemProfilePreset(fields map[string]any, r *config.ReportDefinition) error {
	if len(r.SystemProfileField) == 0 {
		return fmt.Errorf("must set a non-empty system_profile_field")
	}
	hasExperimentIds := containsSystemProfileField(r.SystemProfileField, config.SystemProfileField_EXPERIMENT_IDS)
	if _, has := fields["num_cookie_buckets"]; has {
		if !containsSystemProfileField(r.SystemProfileField, config.SystemProfileField_COOKIE_BUCKET) {
			return fmt.Errorf("num_cookie_buckets needs COOKIE_BUCKET in system_profile_field")
		}
		if r.NumCookieBuckets != allowedNumCookieBuckets {
			return fmt.Errorf("num_cookie_buckets must be %d", allowedNumCookieBuckets)
		}
	}
	if _, has := fields["single_experiment_id_per_row"]; has && !hasExperimentIds {
		return fmt.Errorf("single_experiment_id_per_row needs EXPERIMENT_IDS in system_profile_field")
	}
	if _, has := fields["experiment_id"]; has {
		if len(r.ExperimentId) == 0 {
			return fmt.Errorf("experiment_id must not be empty")
		}
		if !hasExperimentIds {
			return fmt.Errorf("experiment_id needs EXPERIMENT_IDS in system_profile_field")
		}
		if !r.SingleExperimentIdPerRow {
			return fmt.Errorf("experiment_id needs single_experiment_id_per_row: true")
		}
	}
	return nil
}

func parseSystemProfilePresets(rawMap map[string]any) (map[string]map[string]any, error) {
	rawProfiles, exists := rawMap["system_profile_presets"]
	if !exists {
		return nil, nil
	}
	delete(rawMap, "system_profile_presets")

	profilesMap, ok := rawProfiles.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("system_profile_presets must be a mapping")
	}

	profiles := make(map[string]map[string]any, len(profilesMap))
	for _, name := range sortedKeys(profilesMap) {
		fields, ok := profilesMap[name].(map[string]any)
		if !ok || len(fields) == 0 {
			return nil, fmt.Errorf("system_profile_preset %q must be a non-empty mapping", name)
		}
		if err := yamlpb.RejectJSONFieldNames(fields, reportDescriptor); err != nil {
			return nil, fmt.Errorf("system_profile_preset %q: %v", name, err)
		}
		for _, k := range sortedKeys(fields) {
			if !allowedSystemProfilePresetKeys[k] {
				return nil, fmt.Errorf("system_profile_preset %q may not set %q; a system profile preset may set only %s", name, k, strings.Join(sortedKeys(allowedSystemProfilePresetKeys), ", "))
			}
		}
		// Check the values here, so a bad value fails even when no report uses
		// the profile.
		var r config.ReportDefinition
		if err := yamlpb.UnmarshalMap(fields, &r); err != nil {
			return nil, fmt.Errorf("system_profile_preset %q: %v", name, err)
		}
		if err := checkSystemProfilePreset(fields, &r); err != nil {
			return nil, fmt.Errorf("system_profile_preset %q: %v", name, err)
		}
		profiles[name] = fields
	}
	return profiles, nil
}

// systemProfilePresetName returns the profile name in raw, which must be a non-empty
// string naming one of profiles.
func systemProfilePresetName(raw any, profiles map[string]map[string]any) (string, error) {
	name, ok := raw.(string)
	if !ok || name == "" {
		return "", fmt.Errorf("system_profile_preset must be a non-empty string")
	}
	if _, exists := profiles[name]; !exists {
		return "", fmt.Errorf("unknown system_profile_preset %q", name)
	}
	return name, nil
}

// copySystemProfilePreset copies profile's fields onto reportMap. A report may not
// also set a field that the profile sets; copySystemProfilePreset returns the first
// such field instead of copying anything.
func copySystemProfilePreset(reportMap, profile map[string]any) (conflict string) {
	for _, k := range sortedKeys(profile) {
		if _, has := reportMap[k]; has {
			return k
		}
	}
	for k, v := range profile {
		reportMap[k] = cloneJSONValue(v)
	}
	return ""
}

// resolveSystemProfilePresets reads the top-level system_profile_presets block and copies
// the named profile onto each report: the report's own system_profile_preset, or
// else project_defaults.system_profile_preset unless the report writes
// system_profile_field itself. It leaves project_defaults.system_profile_preset in
// rawMap so ProjectDefaults keeps it, and rejects unknown and unused
// profiles.
func resolveSystemProfilePresets(rawMap map[string]any) error {
	profiles, err := parseSystemProfilePresets(rawMap)
	if err != nil {
		return err
	}
	used := make(map[string]bool, len(profiles))

	defaultName := ""
	if defaults, ok := rawMap["project_defaults"].(map[string]any); ok {
		if raw, has := defaults["system_profile_preset"]; has {
			if defaultName, err = systemProfilePresetName(raw, profiles); err != nil {
				return fmt.Errorf("project_defaults: %v", err)
			}
			used[defaultName] = true
		}
	}

	err = forEachRawReport(rawMap, func(reportMap map[string]any, metricLabel, reportLabel string) error {
		if raw, has := reportMap["system_profile_preset"]; has {
			name, err := systemProfilePresetName(raw, profiles)
			if err != nil {
				return fmt.Errorf("metric %q, report %q: %v", metricLabel, reportLabel, err)
			}
			used[name] = true
			delete(reportMap, "system_profile_preset")
			if k := copySystemProfilePreset(reportMap, profiles[name]); k != "" {
				return fmt.Errorf("metric %q, report %q: report using system_profile_preset %q may not also set %s", metricLabel, reportLabel, name, k)
			}
			return nil
		}
		if defaultName == "" {
			return nil
		}
		// A report that writes its own system_profile_field, even an empty one,
		// doesn't use the default profile.
		if _, has := reportMap["system_profile_field"]; has {
			return nil
		}
		if k := copySystemProfilePreset(reportMap, profiles[defaultName]); k != "" {
			return fmt.Errorf("metric %q, report %q: report may not set %s, which project_defaults.system_profile_preset %q sets; set system_profile_preset or system_profile_field to use other system profile fields", metricLabel, reportLabel, k, defaultName)
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, name := range sortedKeys(profiles) {
		if !used[name] {
			return fmt.Errorf("unused system_profile_preset %q", name)
		}
	}
	return nil
}

// allowedAggregationPresetKeys lists the report fields an aggregation preset may
// set: how a report aggregates and when it reports. Everything else (report
// identity, system profile, privacy, release stage, consent, and any field
// added to ReportDefinition later) stays on each report, so a new field can
// only come from a preset after someone adds it here on purpose.
var allowedAggregationPresetKeys = map[string]bool{
	"report_type":                              true,
	"local_aggregation_period":                 true,
	"local_aggregation_procedure":              true,
	"local_aggregation_procedure_percentile_n": true,
	"system_profile_selection":                 true,
	"reporting_interval":                       true,
}

func parseAggregationPresets(rawMap map[string]any) (map[string]map[string]any, error) {
	rawPresets, exists := rawMap["aggregation_presets"]
	if !exists {
		return nil, nil
	}
	delete(rawMap, "aggregation_presets")

	presetsMap, ok := rawPresets.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("aggregation_presets must be a mapping")
	}

	presets := make(map[string]map[string]any, len(presetsMap))
	for _, name := range sortedKeys(presetsMap) {
		fields, ok := presetsMap[name].(map[string]any)
		if !ok || len(fields) == 0 {
			return nil, fmt.Errorf("aggregation_preset %q must be a non-empty mapping", name)
		}
		if err := yamlpb.RejectJSONFieldNames(fields, reportDescriptor); err != nil {
			return nil, fmt.Errorf("aggregation_preset %q: %v", name, err)
		}
		for _, k := range sortedKeys(fields) {
			if !allowedAggregationPresetKeys[k] {
				return nil, fmt.Errorf("aggregation_preset %q may not set %q; an aggregation preset may set only %s", name, k, strings.Join(sortedKeys(allowedAggregationPresetKeys), ", "))
			}
		}
		// Check the values too, so a bad value fails here even when every report
		// that uses the preset overrides that key.
		if err := yamlpb.UnmarshalMap(fields, &config.ReportDefinition{}); err != nil {
			return nil, fmt.Errorf("aggregation_preset %q: %v", name, err)
		}
		presets[name] = fields
	}
	return presets, nil
}

// resolveAggregationPresets reads the top-level aggregation_presets block and
// copies the preset each report names onto the report. A key the report sets
// itself replaces the preset's value. Unknown and unused presets are errors.
func resolveAggregationPresets(rawMap map[string]any) error {
	presets, err := parseAggregationPresets(rawMap)
	if err != nil {
		return err
	}
	used := make(map[string]bool, len(presets))
	err = forEachRawReport(rawMap, func(reportMap map[string]any, metricLabel, reportLabel string) error {
		raw, has := reportMap["aggregation_preset"]
		if !has {
			return nil
		}
		name, ok := raw.(string)
		if !ok || name == "" {
			return fmt.Errorf("metric %q, report %q: aggregation_preset must be a non-empty string", metricLabel, reportLabel)
		}
		fields, exists := presets[name]
		if !exists {
			return fmt.Errorf("metric %q, report %q: unknown aggregation_preset %q", metricLabel, reportLabel, name)
		}
		used[name] = true
		delete(reportMap, "aggregation_preset")
		for k, v := range fields {
			if _, reportHasKey := reportMap[k]; !reportHasKey {
				reportMap[k] = cloneJSONValue(v)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(presets) {
		if !used[name] {
			return fmt.Errorf("unused aggregation_preset %q", name)
		}
	}
	return nil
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
	if err := rejectRawKeyJSONNamesInFile(rawMap); err != nil {
		return fmt.Errorf("Error while parsing yaml: %v", err)
	}
	if err := resolveSystemProfilePresets(rawMap); err != nil {
		return fmt.Errorf("Error while parsing yaml: %v", err)
	}
	if err := resolveAggregationPresets(rawMap); err != nil {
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
