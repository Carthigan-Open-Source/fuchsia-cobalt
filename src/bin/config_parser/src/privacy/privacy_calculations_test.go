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

func TestGetEventVectorBufferMax(t *testing.T) {
	var eventVectorBufferMax uint64 = 5
	var maxEventCode uint32 = 2

	dimensionMaxEventCode := config.MetricDefinition_MetricDimension{
		Dimension:    "dim0",
		MaxEventCode: maxEventCode,
	}
	dimensionNoMaxEventCode := config.MetricDefinition_MetricDimension{
		Dimension:  "dim1",
		EventCodes: map[uint32]string{0: "event0", 1: "event1", 5: "event5"},
	}
	metricDimensions := []*config.MetricDefinition_MetricDimension{
		&dimensionMaxEventCode,
		&dimensionNoMaxEventCode,
	}
	metricWithDimensions := config.MetricDefinition{
		MetricName:       "MetricWithDimensions",
		MetricDimensions: metricDimensions,
	}

	reportMaxSet := config.ReportDefinition{
		ReportName:           "ReportWithEventVectorBufferMaxSet",
		EventVectorBufferMax: eventVectorBufferMax,
	}
	reportMaxUnset := config.ReportDefinition{
		ReportName: "ReportWithEventVectorBufferMaxUnset",
	}
	var tests = []struct {
		metric   *config.MetricDefinition
		report   *config.ReportDefinition
		expected uint64
	}{
		{&metricWithDimensions, &reportMaxSet, uint64(eventVectorBufferMax)},
		{&metricWithDimensions, &reportMaxUnset, uint64((maxEventCode + 1) * 3)},
	}
	for _, test := range tests {
		result, err := GetEventVectorBufferMax(test.metric, test.report)
		if err != nil {
			t.Errorf("GetEventVectorBufferMax() unexpected error for metric %s and report %s: %v",
				test.metric.MetricName, test.report.ReportName, err)
		}
		if result != test.expected {
			t.Errorf("eventVectorBufferMax() for metric %s and report %s: expected %d, got %d",
				test.metric.MetricName, test.report.ReportName, test.expected, result)
		}
	}
}

func TestGetNumEventVectors(t *testing.T) {
	// Valid single dimension.
	metricSingleDim := &config.MetricDefinition{
		MetricName: "SingleDim",
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{
				Dimension:    "dim0",
				MaxEventCode: 10,
			},
		},
	}
	num, err := GetNumEventVectors(metricSingleDim)
	if err != nil {
		t.Fatalf("GetNumEventVectors() unexpected error: %v", err)
	}
	if num != 11 {
		t.Errorf("GetNumEventVectors() expected 11, got %d", num)
	}

	// 5 dimensions with MaxInt32 event codes each: (2^31)^5 = 2^155 -> overflows uint64.
	metricOverflow5Dims := &config.MetricDefinition{
		MetricName: "Overflow5Dims",
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{Dimension: "d0", MaxEventCode: 2147483647},
			{Dimension: "d1", MaxEventCode: 2147483647},
			{Dimension: "d2", MaxEventCode: 2147483647},
			{Dimension: "d3", MaxEventCode: 2147483647},
			{Dimension: "d4", MaxEventCode: 2147483647},
		},
	}
	if _, err := GetNumEventVectors(metricOverflow5Dims); err == nil {
		t.Errorf("GetNumEventVectors() expected overflow error for 5 large dimensions, got nil")
	}

	// Product that would wrap around to 0 mod 2^64.
	metricOverflowWrapZero := &config.MetricDefinition{
		MetricName: "OverflowWrapZero",
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{Dimension: "d0", MaxEventCode: (1 << 32) - 1}, // 2^32
			{Dimension: "d1", MaxEventCode: (1 << 32) - 1}, // 2^32 -> product 2^64 = 0 mod 2^64
		},
	}
	if _, err := GetNumEventVectors(metricOverflowWrapZero); err == nil {
		t.Errorf("GetNumEventVectors() expected overflow error when product is 2^64, got nil")
	}
}

func TestGetNumPrivateIndices_Overflow(t *testing.T) {
	// Base metric with large number of event vectors (2^60) using 2 dimensions.
	metricLarge := &config.MetricDefinition{
		MetricName: "LargeMetric",
		MetricType: config.MetricDefinition_OCCURRENCE,
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{Dimension: "d0", MaxEventCode: (1 << 30) - 1},
			{Dimension: "d1", MaxEventCode: (1 << 30) - 1},
		},
	}

	// 1. FLEETWIDE_OCCURRENCE_COUNTS with NumIndexPoints: 2^60 * 2^10 = 2^70 -> overflows.
	reportOccurrence := &config.ReportDefinition{
		ReportName:     "OccurrenceReport",
		ReportType:     config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		NumIndexPoints: 1 << 10,
	}
	if _, err := GetNumPrivateIndices(metricLarge, reportOccurrence); err == nil {
		t.Errorf("GetNumPrivateIndices() expected overflow error for FLEETWIDE_OCCURRENCE_COUNTS, got nil")
	}

	// 2. FLEETWIDE_MEANS: 2 * 2^60 * 16 = 2^65 -> overflows.
	reportMeans := &config.ReportDefinition{
		ReportName:     "MeansReport",
		ReportType:     config.ReportDefinition_FLEETWIDE_MEANS,
		NumIndexPoints: 16,
	}
	if _, err := GetNumPrivateIndices(metricLarge, reportMeans); err == nil {
		t.Errorf("GetNumPrivateIndices() expected overflow error for FLEETWIDE_MEANS, got nil")
	}

	// 3. UNIQUE_DEVICE_HISTOGRAMS: 2^60 * 1024 buckets = 2^70 -> overflows.
	reportHist := &config.ReportDefinition{
		ReportName: "HistReport",
		ReportType: config.ReportDefinition_UNIQUE_DEVICE_HISTOGRAMS,
		IntBuckets: &config.IntegerBuckets{
			Buckets: &config.IntegerBuckets_Linear{
				Linear: &config.LinearIntegerBuckets{
					NumBuckets: 1024,
				},
			},
		},
	}
	if _, err := GetNumPrivateIndices(metricLarge, reportHist); err == nil {
		t.Errorf("GetNumPrivateIndices() expected overflow error for UNIQUE_DEVICE_HISTOGRAMS, got nil")
	}

	// 4. FLEETWIDE_HISTOGRAMS: 2^60 * 32 buckets * 32 index points = 2^70 -> overflows.
	metricIntegerLarge := &config.MetricDefinition{
		MetricName: "IntegerMetricLarge",
		MetricType: config.MetricDefinition_INTEGER,
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{Dimension: "d0", MaxEventCode: (1 << 30) - 1},
			{Dimension: "d1", MaxEventCode: (1 << 30) - 1},
		},
	}
	reportFleetHist := &config.ReportDefinition{
		ReportName:     "FleetHistReport",
		ReportType:     config.ReportDefinition_FLEETWIDE_HISTOGRAMS,
		NumIndexPoints: 32,
		IntBuckets: &config.IntegerBuckets{
			Buckets: &config.IntegerBuckets_Linear{
				Linear: &config.LinearIntegerBuckets{
					NumBuckets: 32,
				},
			},
		},
	}
	if _, err := GetNumPrivateIndices(metricIntegerLarge, reportFleetHist); err == nil {
		t.Errorf("GetNumPrivateIndices() expected overflow error for FLEETWIDE_HISTOGRAMS, got nil")
	}

	// 5. STRING_COUNTS: 10 * 5 * 2^60 = 50 * 2^60 > 2^64 -> overflows.
	metricStringLarge := &config.MetricDefinition{
		MetricName: "StringMetricLarge",
		MetricType: config.MetricDefinition_STRING,
		MetricDimensions: []*config.MetricDefinition_MetricDimension{
			{Dimension: "d0", MaxEventCode: (1 << 30) - 1},
			{Dimension: "d1", MaxEventCode: (1 << 30) - 1},
		},
	}
	reportString := &config.ReportDefinition{
		ReportName: "StringReport",
		ReportType: config.ReportDefinition_STRING_COUNTS,
	}
	if _, err := GetNumPrivateIndices(metricStringLarge, reportString); err == nil {
		t.Errorf("GetNumPrivateIndices() expected overflow error for STRING_COUNTS, got nil")
	}
}
