// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package privacy

import (
	"config"
	"fmt"
	"math"
)

type ErrorCalculator struct {
	calc PrivacyEncodingParamsCalculator
}

// Public factory method for creating an ErrorCalculator given a
// PrivacyEncodingParamsCalculator.
func NewErrorCalculator(paramsCalc PrivacyEncodingParamsCalculator) *ErrorCalculator {
	return &ErrorCalculator{paramsCalc}
}

// Given a |metric|, |report|, and |params|, estimates the report row error.
//
// TODO(jaredweinstein): implement estimates for other report types.
func (e *ErrorCalculator) Estimate(metric *config.MetricDefinition, report *config.ReportDefinition, epsilon float64, population uint64) (estimate float64, err error) {
	reportType := report.GetReportType()

	sparsity, err := getSparsityForReport(metric, report)
	if err != nil {
		return -1, err
	}

	populationConstant := e.calc.constants.population
	privacyEncodingParams, err := e.calc.GetPrivacyEncodingParams(epsilon, populationConstant, sparsity)
	if err != nil {
		return -1, err
	}

	switch reportType {
	case config.ReportDefinition_UNIQUE_DEVICE_COUNTS:
		return rootMeanSquareError(population, privacyEncodingParams.ProbBitFlip), nil
	default:
		reportType := config.ReportDefinition_ReportType_name[int32(reportType)]
		return -1, fmt.Errorf("Error estimation is not supported for reports of type %s", reportType)
	}
}

// Compute the RMSE given a report's |probBitFlip| and estimated |population| size.
func rootMeanSquareError(population uint64, probBitFlip float64) float64 {
	return math.Sqrt(float64(population)*probBitFlip*(1-probBitFlip)) / (1 - 2*probBitFlip)
}
