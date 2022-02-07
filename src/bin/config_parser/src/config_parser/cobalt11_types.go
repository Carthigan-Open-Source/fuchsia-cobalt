// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_parser

import (
	"config"
)

// Metric types introduced in Cobalt 1.1.
var Cobalt11MetricTypesSet = map[config.MetricDefinition_MetricType]bool{
	config.MetricDefinition_OCCURRENCE:        true,
	config.MetricDefinition_INTEGER:           true,
	config.MetricDefinition_INTEGER_HISTOGRAM: true,
	config.MetricDefinition_STRING:            true,
}

// Report types introduced in Cobalt 1.1.
var Cobalt11ReportTypesSet = map[config.ReportDefinition_ReportType]bool{
	config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS: true,
	config.ReportDefinition_UNIQUE_DEVICE_COUNTS:        true,
	config.ReportDefinition_UNIQUE_DEVICE_HISTOGRAMS:    true,
	config.ReportDefinition_HOURLY_VALUE_HISTOGRAMS:     true,
	config.ReportDefinition_FLEETWIDE_HISTOGRAMS:        true,
	config.ReportDefinition_FLEETWIDE_MEANS:             true,
	config.ReportDefinition_UNIQUE_DEVICE_NUMERIC_STATS: true,
	config.ReportDefinition_HOURLY_VALUE_NUMERIC_STATS:  true,
	config.ReportDefinition_STRING_COUNTS:               true,
	config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS: true,
}
