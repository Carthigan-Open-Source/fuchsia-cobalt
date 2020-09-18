// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package privacy

import (
	"config"
	"testing"

	"github.com/golang/glog"
)

// The try-bots expect glog to be imported, but we do not use it.
var _ = glog.Info

var metric = config.MetricDefinition{
	EventCodeBufferMax: 5,
}

func TestEstimateWithEpsilon(t *testing.T) {
	privacyParamsCalculator, err := newPrivacyEncodingParamsCalculatorFromRecords(testEpsilonRecords, testPopulationRecords, testParamRecords)
	if err != nil {
		t.Fatal("Failed to create PrivacyEncodingParamsCalculator")
	}
	errorCalculator := NewErrorCalculator(*privacyParamsCalculator)

	testMetric := config.MetricDefinition{
		MetricName: "Occurrence",
		MetricType: config.MetricDefinition_OCCURRENCE,
	}
	testReport := config.ReportDefinition{
		ReportName:                "UniqueDeviceCounts",
		ReportType:                config.ReportDefinition_UNIQUE_DEVICE_COUNTS,
		LocalAggregationProcedure: config.ReportDefinition_SELECT_FIRST,
	}
	unsupportedReport := config.ReportDefinition{
		ReportName: "FleetwideMeans",
		ReportType: config.ReportDefinition_FLEETWIDE_MEANS,
	}

	type args struct {
		metric     *config.MetricDefinition
		report     *config.ReportDefinition
		epsilon    float64
		population uint64
	}
	var tests = []struct {
		input    args
		valid    bool
		expected float64
	}{
		{args{&testMetric, &testReport, 1, 10000}, true, 4.935511431266572},
		{args{&testMetric, &testReport, 10, 10000}, true, 3.014414887122711},
		{args{&testMetric, &testReport, 1, 20000}, true, 6.979867203344631},

		// Invalid input:
		// This report type is not currently supported.
		{args{&testMetric, &unsupportedReport, 1, 10000}, false, 1.0},
	}

	for _, test := range tests {
		result, err := errorCalculator.Estimate(test.input.metric, test.input.report, test.input.epsilon, test.input.population)
		if test.valid && err != nil {
			t.Errorf("Estimate failed for report %v: %v", test.input.report.ReportName, err)
		} else if !test.valid && err == nil {
			t.Errorf("Estimate accepted invalid report: %v", test.input.report.ReportName)
		} else if test.valid && result != test.expected {
			t.Errorf("Estimate for report %v (epsilon: %v, population: %v): expected %v, got %v", test.input.report.ReportName, test.input.epsilon, test.input.population, test.expected, result)
		}
	}
}
