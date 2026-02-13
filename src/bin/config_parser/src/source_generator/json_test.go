// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// Tests the constructors for formatting JSON output.

package source_generator

import (
	"config"
	"reflect"
	"testing"
)

var testParamRecords = [][]string{
	{"1.0", "10000", "1", "0.0024182694032788277", "9"},
	{"1.0", "20000", "1", "0.0013450710102915764", "10"},
	{"1.0", "10000", "2", "0.004249398596584797", "7"},
	{"1.0", "20000", "2", "0.002368534915149212", "9"},
	{"1.0", "10000", "10", "0.019537480548024178", "4"},
	{"1.0", "20000", "10", "0.011127800680696964", "5"},
	{"5.0", "10000", "1", "0.000906200148165226", "12"},
	{"5.0", "20000", "1", "0.000491277314722538", "15"},
	{"5.0", "10000", "2", "0.0009743086993694305", "12"},
	{"5.0", "20000", "2", "0.0005256505683064461", "14"},
	{"5.0", "10000", "10", "0.0014028092846274376", "10"},
	{"5.0", "20000", "10", "0.0007524723187088966", "13"},
}

func constructTestJsonOutputter(t *testing.T) jsonOutputter {
	return jsonOutputter{}
}

func TestConstructorsHandleNil(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	r := jo.makeJSONReport(nil, nil)
	if reflect.DeepEqual(r, (jsonReport{})) == false {
		t.Errorf("makeJSONReport failed to return empty report got = %#v", r)
	}
	m := jo.makeJSONMetric(nil)
	if reflect.DeepEqual(m, (jsonMetric{})) == false {
		t.Errorf("makeJSONMetric failed to return empty metric got = %#v", m)
	}
	p := jo.makeJSONProject(nil)
	if reflect.DeepEqual(p, (jsonProject{})) == false {
		t.Errorf("makeJSONProject failed to return empty project got = %#v", p)
	}
	c := jo.makeJSONCustomer(nil)
	if reflect.DeepEqual(c, (jsonCustomer{})) == false {
		t.Errorf("makeJSONCustomer failed to return empty customer got = %#v", c)
	}
	rg := jo.makeJSONRegistry(nil)
	if reflect.DeepEqual(rg, (jsonRegistry{})) == false {
		t.Errorf("makeJSONRegistry failed to return empty registry got = %#v", rg)
	}
}

func TestMakeJSONReport(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	id := uint32(123456789)
	systemProfile := []config.SystemProfileField{config.SystemProfileField_OS, config.SystemProfileField_ARCH}
	aggregationPercentile := uint32(80)
	eventVectorBufferMax := uint64(10)
	stringBufferMax := uint32(1234)
	experimentId := []int64{123456789, 987654321}

	r := config.ReportDefinition{
		ReportName:                           name,
		Id:                                   id,
		ReportType:                           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyMechanism:                     config.ReportDefinition_SHUFFLED_DIFFERENTIAL_PRIVACY,
		EventVectorBufferMax:                 eventVectorBufferMax,
		StringBufferMax:                      stringBufferMax,
		SystemProfileField:                   systemProfile,
		LocalAggregationPeriod:               config.WindowSize_WINDOW_7_DAYS,
		LocalAggregationProcedure:            config.ReportDefinition_SUM_PROCEDURE,
		LocalAggregationProcedurePercentileN: aggregationPercentile,
		ExperimentId:                         experimentId,
	}
	m := config.MetricDefinition{
		MetricName: name,
		Id:         id,
		MetricType: config.MetricDefinition_OCCURRENCE,
	}

	want := jsonReport{
		Name:                                 name,
		Id:                                   id,
		ReportType:                           "FLEETWIDE_OCCURRENCE_COUNTS",
		ReportTypeId:                         int32(config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS),
		PrivacyMechanism:                     "SHUFFLED_DIFFERENTIAL_PRIVACY",
		EventVectorBufferMax:                 eventVectorBufferMax,
		StringBufferMax:                      stringBufferMax,
		SystemProfileField:                   []string{"OS", "ARCH"},
		LocalAggregationPeriod:               7,
		LocalAggregationProcedure:            "SUM_PROCEDURE",
		LocalAggregationProcedurePercentileN: aggregationPercentile,
		ExperimentId:                         experimentId,
	}

	got := jo.makeJSONReport(&r, &m)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONReport(%#v)\n\n GOT: %#v\nWANT: %#v", r, got, want)
	}
}

func TestMakeJSONReport_SingleExperimentIdPerRow(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	id := uint32(123456789)
	r := config.ReportDefinition{
		ReportName:               name,
		Id:                       id,
		ReportType:               config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyMechanism:         config.ReportDefinition_PRIVACY_MECHANISM_UNSPECIFIED,
		SingleExperimentIdPerRow: true,
	}
	m := config.MetricDefinition{
		MetricName: name,
		Id:         id,
		MetricType: config.MetricDefinition_OCCURRENCE,
	}

	want := jsonReport{
		Name:                      name,
		Id:                        id,
		ReportType:                "FLEETWIDE_OCCURRENCE_COUNTS",
		ReportTypeId:              int32(config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS),
		PrivacyMechanism:          "PRIVACY_MECHANISM_UNSPECIFIED",
		LocalAggregationProcedure: "LOCAL_AGGREGATION_PROCEDURE_UNSET",
		SingleExperimentIdPerRow:  true,
	}

	got := jo.makeJSONReport(&r, &m)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONReport (with SingleExperimentIdPerRow set) \n\n GOT: %#v\nWANT: %#v", got, want)
	}

	r.SingleExperimentIdPerRow = false
	want.SingleExperimentIdPerRow = false

	got = jo.makeJSONReport(&r, &m)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONReport (without SingleExperimentIdPerRow set) \n\n GOT: %#v\nWANT: %#v", got, want)
	}
}

func TestMakeJSONMetric(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	id := uint32(123456789)
	expirationDate := "2019/11/05"
	reports := []*config.ReportDefinition{nil, nil}
	meta := config.MetricDefinition_Metadata{
		ExpirationDate: expirationDate,
	}
	dimension := []*config.MetricDefinition_MetricDimension{
		&config.MetricDefinition_MetricDimension{
			Dimension:    "test_dimension",
			MaxEventCode: 3,
		},
	}
	metricUnitOther := "test_metric_unit"
	candidateFile := "test_candidate_file_string"

	m := config.MetricDefinition{
		MetricName:       name,
		Id:               id,
		MetricType:       config.MetricDefinition_OCCURRENCE,
		MetaData:         &meta,
		MetricDimensions: dimension,
		MetricSemantics: []config.MetricSemantics{
			config.MetricSemantics_CPU,
			config.MetricSemantics_DATA_SIZE,
		},
		MetricUnits:         config.MetricUnits_NANOSECONDS,
		MetricUnitsOther:    metricUnitOther,
		StringCandidateFile: candidateFile,
		Reports:             reports,
	}

	emptyReports := []jsonReport{jsonReport{}, jsonReport{}}
	want := jsonMetric{
		Name:                name,
		Id:                  id,
		MetricType:          "OCCURRENCE",
		ExpirationDate:      expirationDate,
		Dimensions:          []string{"test_dimension"},
		MaxEventCode:        []uint32{3},
		Semantics:           []string{"CPU", "DATA_SIZE"},
		Units:               "NANOSECONDS",
		UnitsOther:          metricUnitOther,
		StringCandidateFile: candidateFile,
		Reports:             emptyReports,
	}

	got := jo.makeJSONMetric(&m)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONMetric(%#v)\n\n GOT: %#v\nWANT: %#v", m, got, want)
	}
}

func TestMakeJSONMetricEmptyMetadata(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	reports := []*config.ReportDefinition{nil, nil}
	m := config.MetricDefinition{
		MetricName: name,
		MetaData:   nil,
		Reports:    reports,
	}

	emptyReports := []jsonReport{jsonReport{}, jsonReport{}}
	want := jsonMetric{
		Name:       name,
		MetricType: "UNSET",
		Units:      "METRIC_UNITS_OTHER",
		Reports:    emptyReports,
	}

	got := jo.makeJSONMetric(&m)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONMetric(%#v)\n\n GOT: %#v\nWANT: %#v", m, got, want)
	}
}

func TestMakeJSONProject(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	id := uint32(123456789)
	metrics := []*config.MetricDefinition{nil, nil}
	contact := "contact_test_string"
	p := config.ProjectConfig{
		ProjectName:    name,
		ProjectId:      id,
		Metrics:        metrics,
		ProjectContact: contact,
	}

	emptyMetrics := []jsonMetric{jsonMetric{}, jsonMetric{}}
	want := jsonProject{
		Name:    name,
		Id:      id,
		Contact: contact,
		Metrics: emptyMetrics,
	}

	got := jo.makeJSONProject(&p)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONProject(%#v)\n\n GOT: %#v\nWANT: %#v", p, got, want)
	}
}

func TestMakeJSONCustomer(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	name := "test_name"
	id := uint32(123456789)
	projects := []*config.ProjectConfig{nil, nil}
	c := config.CustomerConfig{
		CustomerName: name,
		CustomerId:   id,
		Projects:     projects,
	}

	emptyProjects := []jsonProject{jsonProject{}, jsonProject{}}
	want := jsonCustomer{
		Name:     name,
		Id:       id,
		Projects: emptyProjects,
	}

	got := jo.makeJSONCustomer(&c)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONCustomer(%#v)\n\n GOT: %#v\nWANT: %#v", c, got, want)
	}
}

func TestMakeJSONRegistry(t *testing.T) {
	jo := constructTestJsonOutputter(t)
	customers := []*config.CustomerConfig{nil, nil}
	r := config.CobaltRegistry{
		Customers: customers,
	}

	emptyCustomers := []jsonCustomer{jsonCustomer{}, jsonCustomer{}}
	want := jsonRegistry{
		Customers: emptyCustomers,
	}

	got := jo.makeJSONRegistry(&r)
	if reflect.DeepEqual(want, got) == false {
		t.Errorf("makeJSONRegistry(%#v)\n\n GOT: %#v\nWANT: %#v", r, got, want)
	}
}
