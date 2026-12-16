// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.
//
// Calculations needed for privacy enabled reports.

package privacy

import (
	"config"
	"fmt"
	"math"
)

// Returns the product of uint64 factors, or an error if any multiplication overflows uint64.
func safeMulUint64(factors ...uint64) (uint64, error) {
	var result uint64 = 1
	for _, factor := range factors {
		if factor == 0 {
			return 0, nil
		}
		if result > math.MaxUint64/factor {
			return 0, fmt.Errorf("multiplication overflow: %d * %d exceeds uint64 max", result, factor)
		}
		result *= factor
	}
	return result, nil
}

// Returns the maximum number of event vectors for which a device stores local aggregates.
// This is either the event_vector_buffer_max value specified in the ReportDefinition, or
// (if that field is unset) the total number of valid event vectors for the parent metric.
func GetEventVectorBufferMax(metric *config.MetricDefinition, report *config.ReportDefinition) (bufferMax uint64, err error) {
	if report.EventVectorBufferMax != 0 {
		return report.EventVectorBufferMax, nil
	}
	return GetNumEventVectors(metric)
}

// Returns the total number of valid event vectors for a MetricDefinition.
func GetNumEventVectors(metric *config.MetricDefinition) (numEventVectors uint64, err error) {
	numEventVectors = 1
	for _, dim := range metric.MetricDimensions {
		codes := numEventCodes(dim)
		numEventVectors, err = safeMulUint64(numEventVectors, codes)
		if err != nil {
			return 0, fmt.Errorf("integer overflow calculating number of event vectors: %w", err)
		}
	}
	return numEventVectors, nil
}

// A helper function returning the number of valid event codes for a MetricDimension.
func numEventCodes(dim *config.MetricDefinition_MetricDimension) (numEventCodes uint64) {
	if dim.MaxEventCode != 0 {
		return uint64(dim.MaxEventCode) + 1
	}
	return uint64(len(dim.EventCodes))
}

// Returns the number of histogram buckets in an IntegerBuckets.
func GetNumHistogramBuckets(buckets *config.IntegerBuckets) (numBuckets uint64, err error) {
	switch buckets.Buckets.(type) {
	case *config.IntegerBuckets_Exponential:
		numBuckets, err = uint64(buckets.GetExponential().GetNumBuckets()), nil
	case *config.IntegerBuckets_Linear:
		numBuckets, err = uint64(buckets.GetLinear().GetNumBuckets()), nil
	case nil:
		err = fmt.Errorf("IntegerBuckets type not set")
	default:
		err = fmt.Errorf("unexpected IntegerBuckets type")
	}
	return numBuckets, err
}

// Returns the dimensions of a CountMin sketch for a report of type StringCounts, or an error if
// the report is of a different type. Currently these dimensions are hard-coded.
func GetCountMinSketchDimensionsForReport(report *config.ReportDefinition) (numCellsPerHash int32, numHashes int32, err error) {
	switch report.ReportType {
	case config.ReportDefinition_STRING_COUNTS,
		config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS:
		{
			numCellsPerHash = 10
			numHashes = 5
			err = nil
		}
	default:
		err = fmt.Errorf("expected report of type StringCounts or UniqueDeviceStringCounts, found %v",
			report.ReportType)
	}
	return numCellsPerHash, numHashes, err
}

// Returns the total number of possible private index values for a report.
func GetNumPrivateIndices(metric *config.MetricDefinition, report *config.ReportDefinition) (numPrivateIndices uint64, err error) {
	numPrivateIndices = 0
	numEventVectors, err := GetNumEventVectors(metric)
	if err != nil {
		return 0, err
	}

	switch report.GetReportType() {
	case config.ReportDefinition_UNIQUE_DEVICE_COUNTS:
		numPrivateIndices = numEventVectors
	case config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS,
		config.ReportDefinition_UNIQUE_DEVICE_NUMERIC_STATS:
		numPrivateIndices, err = safeMulUint64(numEventVectors, uint64(report.GetNumIndexPoints()))
	case config.ReportDefinition_FLEETWIDE_MEANS:
		numPrivateIndices, err = safeMulUint64(2, numEventVectors, uint64(report.GetNumIndexPoints()))
	case config.ReportDefinition_HOURLY_VALUE_HISTOGRAMS,
		config.ReportDefinition_UNIQUE_DEVICE_HISTOGRAMS:
		var numBuckets uint64
		numBuckets, err = GetNumHistogramBuckets(report.GetIntBuckets())
		if err == nil {
			numPrivateIndices, err = safeMulUint64(numEventVectors, numBuckets)
		}
	case config.ReportDefinition_FLEETWIDE_HISTOGRAMS:
		var numBuckets uint64
		switch metric.GetMetricType() {
		case config.MetricDefinition_INTEGER:
			numBuckets, err = GetNumHistogramBuckets(report.GetIntBuckets())
		case config.MetricDefinition_INTEGER_HISTOGRAM:
			numBuckets, err = GetNumHistogramBuckets(metric.GetIntBuckets())
		}
		if err == nil {
			numPrivateIndices, err = safeMulUint64(numEventVectors, numBuckets, uint64(report.GetNumIndexPoints()))
		}
	case config.ReportDefinition_STRING_COUNTS,
		config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS:
		var numCellsPerHash, numHashes int32
		numCellsPerHash, numHashes, err = GetCountMinSketchDimensionsForReport(report)
		if err == nil {
			numPrivateIndices, err = safeMulUint64(uint64(numCellsPerHash), uint64(numHashes), numEventVectors)
		}
	default:
		err = fmt.Errorf("unexpected report type %v", report.ReportType)
	}
	return numPrivateIndices, err
}
