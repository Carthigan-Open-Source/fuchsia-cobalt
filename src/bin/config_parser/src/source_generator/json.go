// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// This file implements outputLanguage for JSON.
package source_generator

import (
	"config"
	"encoding/json"
	"fmt"
	"privacy"
)

type jsonOutputter struct {
	privacyParamsPath string
}

// JSON export structure
// go tags set the field name when exported to JSON data.
type jsonRegistry struct {
	Customers []jsonCustomer `json:"customers"`
}

type jsonCustomer struct {
	Name     string        `json:"name"`
	Id       uint32        `json:"id"`
	Projects []jsonProject `json:"projects"`
}

type jsonProject struct {
	Name    string       `json:"name"`
	Id      uint32       `json:"id"`
	Contact string       `json:"project_contact"`
	Metrics []jsonMetric `json:"metrics"`
}

type jsonMetric struct {
	Name                string       `json:"name"`
	Id                  uint32       `json:"id"`
	MetricType          string       `json:"metric_type"`
	Owners              []string     `json:"owners"`
	ExpirationDate      string       `json:"expiration_date"`
	Dimensions          []string     `json:"dimensions"`
	MaxEventCode        []uint32     `json:"max_event_code"`
	Semantics           []string     `json:"metric_semantics"`
	Units               string       `json:"metric_units"`
	UnitsOther          string       `json:"metric_units_other"`
	EventCodeBufferMax  uint64       `json:"event_code_buffer_max"`
	StringCandidateFile string       `json:"string_candidate_file"`
	StringBufferMax     uint32       `json:"string_buffer_max"`
	ProtoName           string       `json:"proto_name"`
	ReplacementMetricId uint32       `json:"replacement_metric_id"`
	Reports             []jsonReport `json:"reports"`
}

type errorDict map[string]jsonErrorEstimate

type jsonReport struct {
	Name                                 string    `json:"name"`
	Id                                   uint32    `json:"id"`
	ReportType                           string    `json:"report_type"`
	ReportTypeId                         int32     `json:"report_type_id"`
	LocalPrivacyNoiseLevel               string    `json:"local_privacy_noise_level"`
	PrivacyLevel                         string    `json:"privacy_level"`
	ErrorEstimates                       errorDict `json:"error_estimates"`
	CandidateFile                        string    `json:"candidate_file"`
	CandidateList                        []string  `json:"candidate_list"`
	SystemProfileField                   []string  `json:"system_profile_field"`
	AggregationType                      string    `json:"aggregation_type"`
	WindowSize                           []string  `json:"window_size"`
	LocalAggregationPeriod               int32     `json:"local_aggregation_period"`
	LocalAggregationProcedure            string    `json:"local_aggregation_procedure"`
	LocalAggregationProcedurePercentileN uint32    `json:"local_aggregation_procedure_percentile_n"`
}

type jsonErrorEstimate struct {
	Population uint32  `json:"population"`
	Epsilon    float64 `json:"epsilon"`
	Estimate   float64 `json:"estimate"`
}

func (jo *jsonOutputter) makeErrorEstimates(report *config.ReportDefinition, metric *config.MetricDefinition) (estimate errorDict, err error) {
	paramsCalc, err := privacy.NewPrivacyEncodingParamsCalculator(jo.privacyParamsPath)
	if err != nil {
		return nil, err
	}

	errorCalc := privacy.NewErrorCalculator(*paramsCalc)
	if err != nil {
		return nil, err
	}

	population := report.GetReportingThreshold()
	if population == 0 {
		population = 100000
	}

	var estimates = errorDict{}
	for l, _ := range config.ReportDefinition_PrivacyLevel_name {
		level := config.ReportDefinition_PrivacyLevel(l)
		epsilon := paramsCalc.Constants.EpsilonForPrivacyLevel[level]
		errorValue, err := errorCalc.Estimate(metric, report, epsilon, uint64(population))
		if err == nil {
			estimates[level.String()] = jsonErrorEstimate{
				Population: population,
				Epsilon:    epsilon,
				Estimate:   errorValue,
			}
		}
	}
	if len(estimates) == 0 {
		// Most likely, error estimation is not supported for this specific
		// report/metric configuration.
		return nil, nil
	}
	return estimates, nil
}

// JSON struct constructors
func (jo *jsonOutputter) makeJSONReport(report *config.ReportDefinition, metric *config.MetricDefinition) jsonReport {
	if report == nil {
		return jsonReport{}
	}

	var systemProfileField []string
	for _, f := range report.GetSystemProfileField() {
		systemProfileField = append(systemProfileField, f.String())
	}

	var windowSize []string
	for _, ws := range report.GetWindowSize() {
		windowSize = append(windowSize, ws.String())
	}

	estimate, err := jo.makeErrorEstimates(report, metric)
	if err != nil {
		fmt.Println(err)
	}

	return jsonReport{
		Name:                                 report.GetReportName(),
		Id:                                   report.GetId(),
		ReportType:                           report.GetReportType().String(),
		ReportTypeId:                         int32(report.GetReportType()),
		LocalPrivacyNoiseLevel:               report.GetLocalPrivacyNoiseLevel().String(),
		PrivacyLevel:                         report.GetPrivacyLevel().String(),
		ErrorEstimates:                       estimate,
		CandidateFile:                        report.GetCandidateFile(),
		CandidateList:                        report.GetCandidateList(),
		SystemProfileField:                   systemProfileField,
		AggregationType:                      report.GetAggregationType().String(),
		WindowSize:                           windowSize,
		LocalAggregationPeriod:               int32(report.GetLocalAggregationPeriod()),
		LocalAggregationProcedure:            report.GetLocalAggregationProcedure().String(),
		LocalAggregationProcedurePercentileN: report.GetLocalAggregationProcedurePercentileN(),
	}
}

func (jo *jsonOutputter) makeJSONMetric(metric *config.MetricDefinition) jsonMetric {
	if metric == nil {
		return jsonMetric{}
	}

	var expirationDate string
	var owners []string
	if metric.GetMetaData() != nil {
		expirationDate = metric.GetMetaData().GetExpirationDate()
		owners = metric.GetMetaData().GetOwner()
	}
	var reports []jsonReport
	for _, r := range metric.GetReports() {
		reports = append(reports, jo.makeJSONReport(r, metric))
	}

	var dimensions []string
	var maxEventCodes []uint32
	for _, d := range metric.GetMetricDimensions() {
		dimensions = append(dimensions, d.GetDimension())
		maxEventCodes = append(maxEventCodes, d.GetMaxEventCode())
	}

	var semantics []string
	for _, s := range metric.GetMetricSemantics() {
		semantics = append(semantics, s.String())
	}

	return jsonMetric{
		Name:                metric.GetMetricName(),
		Id:                  metric.GetId(),
		MetricType:          metric.GetMetricType().String(),
		Owners:              owners,
		ExpirationDate:      expirationDate,
		Dimensions:          dimensions,
		MaxEventCode:        maxEventCodes,
		Semantics:           semantics,
		Units:               metric.GetMetricUnits().String(),
		UnitsOther:          metric.GetMetricUnitsOther(),
		EventCodeBufferMax:  metric.GetEventCodeBufferMax(),
		StringCandidateFile: metric.GetStringCandidateFile(),
		StringBufferMax:     metric.GetStringBufferMax(),
		ProtoName:           metric.GetProtoName(),
		ReplacementMetricId: metric.GetReplacementMetricId(),
		Reports:             reports,
	}
}

func (jo *jsonOutputter) makeJSONProject(project *config.ProjectConfig) jsonProject {
	if project == nil {
		return jsonProject{}
	}

	var metrics []jsonMetric
	for _, m := range project.GetMetrics() {
		metrics = append(metrics, jo.makeJSONMetric(m))
	}

	return jsonProject{
		Name:    project.GetProjectName(),
		Id:      project.GetProjectId(),
		Contact: project.GetProjectContact(),
		Metrics: metrics,
	}
}

func (jo *jsonOutputter) makeJSONCustomer(customer *config.CustomerConfig) jsonCustomer {
	if customer == nil {
		return jsonCustomer{}
	}

	var projects []jsonProject
	for _, p := range customer.GetProjects() {
		projects = append(projects, jo.makeJSONProject(p))
	}

	return jsonCustomer{
		Name:     customer.GetCustomerName(),
		Id:       customer.GetCustomerId(),
		Projects: projects,
	}
}

func (jo *jsonOutputter) makeJSONRegistry(registry *config.CobaltRegistry) jsonRegistry {
	if registry == nil {
		return jsonRegistry{}
	}

	var customers []jsonCustomer
	for _, c := range registry.GetCustomers() {
		customers = append(customers, jo.makeJSONCustomer(c))
	}

	return jsonRegistry{
		Customers: customers,
	}
}

// Outputs the registry contents in JSON
func (jo *jsonOutputter) JSONOutput(_, filtered *config.CobaltRegistry) (outputBytes []byte, err error) {
	jsonRegistry := jo.makeJSONRegistry(filtered)

	prefix := ""
	indent := "  "
	jsonBytes, err := json.MarshalIndent(jsonRegistry, prefix, indent)
	if err != nil {
		return nil, err
	}

	return jsonBytes, nil
}

// TODO: (jaredweinstein) Remove this deprecated method once call sites are switched.
func JSONOutput(_, filtered *config.CobaltRegistry) (outputBytes []byte, err error) {
	// Invalid privacy param path only prevents error estimate struct from being
	// properly populated.
	jo := jsonOutputter{""}
	return jo.JSONOutput(nil, filtered)
}

// Returns an output formatter for JSON
//
// privacyParamsPath is the string path of the privacy params file to be used for error estimation.
func JSONOutputFactory(privacyParamsPath string) OutputFormatter {
	jo := jsonOutputter{privacyParamsPath}
	return jo.JSONOutput
}
