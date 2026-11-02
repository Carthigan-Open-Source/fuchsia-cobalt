// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package privacy

import (
	"math"
	"testing"

	"gonum.org/v1/gonum/dsp/fourier"
)

// equalWithError compares whether two values are at most error apart
func equalWithError(value1, value2, error float64) bool {
	return math.Abs(value1-value2) <= error
}

// arraysEqual compares if two arrays have the same values.
func arraysEqual(array1 []float64, array2 []float64) bool {
	// Check if the arrays have the same length.
	if len(array1) != len(array2) {
		return false
	}
	// Iterate over the arrays and compare each element.
	for i := range array1 {
		if array1[i] != array2[i] {
			return false
		}
	}
	return true
}

// deepEqualWithError compares two maps that define distributions such that for each value
// corresponding probabilities are compared up to specified additive error.
func deepEqualWithError(distr1, distr2 ProbabilityMassFunction, error float64) bool {
	for key, value := range distr1 {
		if !equalWithError(value, distr2[key], error) {
			return false
		}
	}
	for key, value := range distr2 {
		if !equalWithError(value, distr1[key], error) {
			return false
		}
	}
	return true
}

func TestComputeTruncationValueBounds(t *testing.T) {
	distrArray := []float64{0.1, 0.5, 0.41, 0.07, 0.02}
	truncatedMass := 0.2
	minBound, maxBound, actualTruncatedMass := computeTruncationValueBounds(distrArray, truncatedMass)
	expectedMinBound, expectedMaxBound := 1, 2
	if minBound != expectedMinBound || maxBound != expectedMaxBound {
		t.Errorf(
			"Incorrect result returned by computeTruncationValueBounds: expected (%d, %d), got (%d, %d)",
			expectedMinBound, expectedMaxBound, minBound, maxBound)
	}
	if !equalWithError(actualTruncatedMass, 0.19, 1e-9) {
		t.Errorf(
			"Incorrect truncated mass returned by computeTruncationValueBounds: expected 0.19, got %f",
			actualTruncatedMass)
	}
}

func TestComputeTruncationValueBoundsTruncateAll(t *testing.T) {
	distrArray := []float64{0.1, 0.1, 0.1, 0.1, 0.1}
	truncatedMass := 0.600001
	minBound, maxBound, actualTruncatedMass := computeTruncationValueBounds(distrArray, truncatedMass)
	expectedMinBound, expectedMaxBound := 3, 1
	if minBound != expectedMinBound || maxBound != expectedMaxBound {
		t.Errorf(
			"Incorrect result returned by computeTruncationValueBounds: expected (%d, %d), got (%d, %d)",
			expectedMinBound, expectedMaxBound, minBound, maxBound)
	}
	if !equalWithError(actualTruncatedMass, 0.5, 1e-9) {
		t.Errorf(
			"Incorrect truncated mass returned by computeTruncationValueBounds: expected 0.5, got %f",
			actualTruncatedMass)
	}
}

func TestMinMaxKeyValues(t *testing.T) {
	pmf := ProbabilityMassFunction{
		-1: 0.1,
		5:  0.2,
		2:  0.4,
	}
	minKey, maxKey := minMaxKeyValues(pmf)
	expectedMinKey, expectedMaxKey := -1, 5
	if minKey != expectedMinKey || maxKey != expectedMaxKey {
		t.Errorf(
			"Incorrect result returned by minMaxKeyValue: expected (%d, %d), got (%d, %d)", expectedMinKey, expectedMaxKey, minKey, maxKey)
	}
}

func TestConvertMapToShiftedArrayError(t *testing.T) {
	pmf := ProbabilityMassFunction{
		-1: 0.3,
		1:  0.3,
		3:  0.4,
	}
	size := 3
	_, err := convertMapToShiftedArray(pmf, size)

	if err == nil {
		t.Errorf("Expected error, but no error was found.")
	}
}

func TestConvertMapToShiftedArray(t *testing.T) {
	pmf := ProbabilityMassFunction{
		-1: 0.3,
		1:  0.3,
		3:  0.4,
	}
	size := 6
	shiftedDistr, _ := convertMapToShiftedArray(pmf, size)

	array := []float64{0.3, 0.0, 0.3, 0.0, 0.4, 0.0}
	expectedShiftedDistr := shiftedDistribution{array, -1}
	if !arraysEqual(shiftedDistr.array, expectedShiftedDistr.array) ||
		shiftedDistr.shift != expectedShiftedDistr.shift {
		t.Errorf(
			"Incorrect result of convertMapToShiftedArray. Expected %v, got %v",
			expectedShiftedDistr, shiftedDistr)
	}
}

func TestConvolveHeterogeneousDistributionsNoTruncation(t *testing.T) {
	pmf1 := ProbabilityMassFunction{0: 0.5, 1: 0.5, 2: 0.0}
	pmf2 := ProbabilityMassFunction{0: 0.0, 1: 0.5, 2: 0.5}
	result, actualTruncatedMass, err := convolveHeterogeneousDistributions(pmf1, pmf2, 0)
	if err != nil {
		t.Errorf("ConvolveHeterogeneousDistributions returned error: %s", err.Error())
	}
	if actualTruncatedMass != 0.0 {
		t.Errorf("Expected truncated mass to be 0.0, got %f", actualTruncatedMass)
	}
	expectedPmf := ProbabilityMassFunction{
		0: 0.0,
		1: 0.25,
		2: 0.5,
		3: 0.25,
		4: 0.0,
	}

	if !deepEqualWithError(expectedPmf, result, 0.00001) {
		t.Errorf("Incorrect result of convolution of a pair of distributions: expected %v, got %v", expectedPmf, result)
	}
}

func TestConvolveHeterogeneousDistributionsWithTruncation(t *testing.T) {
	pmf1 := ProbabilityMassFunction{0: 0.1, 1: 0.9, 2: 0.0}
	pmf2 := ProbabilityMassFunction{0: 0.0, 1: 0.9, 2: 0.1}
	result, actualTruncatedMass, err := convolveHeterogeneousDistributions(pmf1, pmf2, 0.2)
	if err != nil {
		t.Errorf("ConvolveHeterogeneousDistributions returned error: %s", err.Error())
	}
	if !equalWithError(actualTruncatedMass, 0.18, 0.000001) {
		t.Errorf("Expected truncated mass to be 0.18, got %f", actualTruncatedMass)
	}
	// Mass of 0.09 at 1 and 3 respectively get truncated.
	expectedPmf := ProbabilityMassFunction{2: 0.82}
	if !deepEqualWithError(expectedPmf, result, 0.00001) {
		t.Errorf("Incorrect result of convolution of a pair of distributions: expected %v, got %v", expectedPmf, result)
	}
}

func TestConvolve1Time(t *testing.T) {
	pmf := ProbabilityMassFunction{0: 0.5, 1: 0.5}
	result, err := convolveHomogeneousDistributions(pmf, 1, 0)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	if !deepEqualWithError(pmf, result, 0.00001) {
		t.Errorf("Incorrect result of 1 convolution computation: expected %v, got %v", pmf, result)
	}
}

func TestConvolve3Times(t *testing.T) {
	pmf := ProbabilityMassFunction{0: 0.5, 1: 0.5}
	result, err := convolveHomogeneousDistributions(pmf, 3, 1e-5)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{
		0: 0.125,
		1: 0.375,
		2: 0.375,
		3: 0.125,
	}
	if !deepEqualWithError(expectedPmf, result, 1e-10) {
		t.Errorf("Incorrect result of 3-convolution computation: expected %v, got %v", expectedPmf, result)
	}
}

func TestConvolve1000Times(t *testing.T) {
	pmf := ProbabilityMassFunction{1: 1.0}
	result, err := convolveHomogeneousDistributions(pmf, 1000, 1e-5)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{1000: 1.0}

	if !deepEqualWithError(expectedPmf, result, 1e-10) {
		t.Errorf("Incorrect result of 1000-convolution computation: expected %v, got %v", expectedPmf, result)
	}
}

func TestComputeKConvolutionTruncationParams(t *testing.T) {
	distrArray := []float64{0.1, 0.4, 0.5}
	minBound, maxBound, err := computeTruncationValueBoundsForHomogeneousConvolution(distrArray, 3, 0.5)
	if err != nil {
		t.Fatalf("computeTruncationValueBoundsForHomogeneousConvolution returned unexpected error: %v", err)
	}
	if minBound != 2 || maxBound != 6 {
		t.Errorf("Incorrect result of computation truncation parameters for KConvolution: expected 2 and 6, got %d and %d", minBound, maxBound)
	}
}

func TestRescaleFFTArray(t *testing.T) {
	distr := []float64{3, 2}
	result := rescaleFFTArray(distr)
	if result[0] != 1.5 || result[1] != 1 {
		t.Errorf("Incorrect result of rescaling of a distribution: expected [0:1.5 1:1], got %v", result)
	}
}

func TestGeneratePLDPessimisticZeroInfiniteMass(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 0.2, 2: 0.8}
	pmfLower := ProbabilityMassFunction{1: 0.5, 2: 0.5}
	result := generatePLD(pmfUpper, pmfLower, -50, 1e-4, true)
	expectedPmf := ProbabilityMassFunction{-9162: 0.2, 4701: 0.8}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedPmf, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDOptimistic(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 0.6, 2: 0.4}
	pmfLower := ProbabilityMassFunction{1: 0.5, 2: 0.5}
	result := generatePLD(pmfUpper, pmfLower, -0.55, 1e-4, false)
	expectedPmf := ProbabilityMassFunction{1823: 0.6}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedPmf, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDSmallandLargeDiscretization(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 0.7, 2: 0.3}
	pmfLower := ProbabilityMassFunction{1: 0.5, 2: 0.5}

	// Small discretization : 1e-6
	result := generatePLD(pmfUpper, pmfLower, -0.55, 1e-6, false)
	expectedPmf := ProbabilityMassFunction{336472: 0.7}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedPmf, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}

	// Large discretization : 1e-2
	result = generatePLD(pmfUpper, pmfLower, -0.55, 1e-2, false)
	expectedPmf = ProbabilityMassFunction{33: 0.7}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedPmf, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGenerateEmptyPLDPessimistic(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 1.0}
	pmfLower := ProbabilityMassFunction{2: 0.5, 4: 0.5}
	result := generatePLD(pmfUpper, pmfLower, -50.0, 1e-4, true)
	if len(result.pmf) != 0 {
		t.Errorf("Incorrect result of PLD generation: expected empty distribution got %v", result.pmf)
	}
	if result.infiniteMass != 1.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 1.0 got %f", result.infiniteMass)
	}
}

func TestGenerateEmptyPLDOptimistic(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 1.0}
	pmfLower := ProbabilityMassFunction{2: 0.5, 4: 0.5}
	result := generatePLD(pmfUpper, pmfLower, -50.0, 1e-4, false)
	if len(result.pmf) != 0 {
		t.Errorf("Incorrect result of PLD generation: expected empty distribution got %v", result.pmf)
	}
	if result.infiniteMass != 1.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 1.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDNonzeroInfiniteMass(t *testing.T) {
	pmfUpper := ProbabilityMassFunction{1: 0.6, 2: 0.4}
	pmfLower := ProbabilityMassFunction{1: 0.5, 3: 0.5}
	result := generatePLD(pmfUpper, pmfLower, -50, 1e-4, true)
	expectedPmf := ProbabilityMassFunction{1824: 0.6}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedPmf, result.pmf)
	}
	if result.infiniteMass != 0.4 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestComposeHeterogeneousPLD(t *testing.T) {
	discretization := 0.01
	pld1 := PrivacyLossDistribution{
		discretization:        discretization,
		infiniteMass:          0.1,
		pmf:                   ProbabilityMassFunction{0: 0.05, 1: 0.7, 2: 0.15},
		pessimisticEstimation: true}
	pld2 := PrivacyLossDistribution{
		discretization:        discretization,
		infiniteMass:          0.05,
		pmf:                   ProbabilityMassFunction{0: 0.2, 1: 0.65, 2: 0.1},
		pessimisticEstimation: true}
	result, err := composeHeterogeneousPLD(&pld1, &pld2, 0.005)
	if err != nil {
		t.Errorf("ComposeHeterogeneousPLD returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{
		0: 0.01,
		1: 0.1725,
		2: 0.49,
		3: 0.1675,
		4: 0.015,
	}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.000001) {
		t.Errorf("Incorrect result of PLD product: expected %v got %v", expectedPmf, result.pmf)
	}
	if !equalWithError(result.infiniteMass, 0.145, 0.000001) {
		t.Errorf("Incorrect result of PLD product: expected infinite mass 0.145 got %f", result.infiniteMass)
	}
}

func TestComposeHeterogeneousPLDWithTruncation(t *testing.T) {
	discretization := 0.01
	pld1 := PrivacyLossDistribution{
		discretization:        discretization,
		infiniteMass:          0.0,
		pmf:                   ProbabilityMassFunction{0: 0.05, 1: 0.9, 2: 0.05},
		pessimisticEstimation: true}
	pld2 := PrivacyLossDistribution{
		discretization:        discretization,
		infiniteMass:          0.0,
		pmf:                   ProbabilityMassFunction{0: 0.1, 1: 0.8, 2: 0.1},
		pessimisticEstimation: true}
	result, err := composeHeterogeneousPLD(&pld1, &pld2, 0.011)
	if err != nil {
		t.Errorf("ComposeHeterogeneousPLD returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{
		1: 0.13,
		2: 0.73,
		3: 0.13,
	}
	if !deepEqualWithError(expectedPmf, result.pmf, 0.000001) {
		t.Errorf("Incorrect result of PLD product: expected %v got %v", expectedPmf, result.pmf)
	}
	if !equalWithError(result.infiniteMass, 0.01, 0.000001) {
		t.Errorf("Incorrect result of PLD product: expected infinite mass 0.01 got %f", result.infiniteMass)
	}
}

func TestComposeHeterogeneousPLDDifferentDiscretizationError(t *testing.T) {
	pld1 := PrivacyLossDistribution{
		discretization:        0.01,
		infiniteMass:          0.0,
		pmf:                   ProbabilityMassFunction{0: 0.3, 1: 0.7},
		pessimisticEstimation: true}
	pld2 := PrivacyLossDistribution{
		discretization:        0.0001,
		infiniteMass:          0.0,
		pmf:                   ProbabilityMassFunction{0: 0.3, 1: 0.7},
		pessimisticEstimation: true}
	_, err := composeHeterogeneousPLD(&pld1, &pld2, 0.005)
	if err == nil {
		t.Errorf("ComposeHeterogeneousPLD didn't return an error while composing PLDs with distinct discretization")
	}
}

func TestSelfCompositionWithTailTruncation(t *testing.T) {
	pld := PrivacyLossDistribution{
		discretization:        0.1,
		infiniteMass:          0.1,
		pmf:                   ProbabilityMassFunction{0: 0.05, 1: 0.7, 2: 0.15},
		pessimisticEstimation: true}
	truncatedMass := 0.001
	result, err := composeHomogeneousPLD(&pld, 4, truncatedMass)
	if err != nil {
		t.Errorf("ComposeHomogeneousPLD returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{
		1: 0.00035,
		2: 0.007425,
		3: 0.07175,
		4: 0.284538,
		5: 0.21525,
		6: 0.066825,
		7: 0.00945,
		8: 0.000506,
	}
	if !deepEqualWithError(expectedPmf, result.pmf, 1e-5) {
		t.Errorf("Incorrect result of PLD self-composition with tail-mass truncation: expected %v, got %v", expectedPmf, result.pmf)
	}
	if !equalWithError(0.3439+truncatedMass, result.infiniteMass, 0.00001) {
		t.Errorf("Incorrect result of PLD self-composition with tail-mass truncation: expected infinite mass %f got %f", 0.1+truncatedMass, result.infiniteMass)
	}
}

func TestPLDSelfComposition(t *testing.T) {
	pld := PrivacyLossDistribution{
		discretization:        0.1,
		infiniteMass:          0.1,
		pmf:                   ProbabilityMassFunction{0: 0.05, 1: 0.7, 2: 0.15},
		pessimisticEstimation: true}
	result, err := composeHomogeneousPLD(&pld, 4, 0)
	if err != nil {
		t.Errorf("ComposeHomogeneousPLD returned error: %s", err.Error())
	}
	expectedPmf := ProbabilityMassFunction{
		0: 0.000006,
		1: 0.00035,
		2: 0.007425,
		3: 0.07175,
		4: 0.284538,
		5: 0.21525,
		6: 0.066825,
		7: 0.00945,
		8: 0.000506,
	}
	if !deepEqualWithError(expectedPmf, result.pmf, 1e-5) {
		t.Errorf("Incorrect result of PLD self-composition: expected %v, got %v", expectedPmf, result.pmf)
	}
	if !equalWithError(0.3439, result.infiniteMass, 0.0001) {
		t.Errorf("Incorrect result of PLD self-composition: expected infinite mass %f got %f", 0.3439, result.infiniteMass)
	}
}

func TestGetDeltaForPrivacyLossDistribution(t *testing.T) {
	pmf := ProbabilityMassFunction{
		1824:  0.6,
		-2231: 0.4,
	}
	infMass := 0.0

	pld := PrivacyLossDistribution{
		discretization:        0.0001,
		infiniteMass:          infMass,
		pmf:                   pmf,
		pessimisticEstimation: false}

	divergence := pld.getDeltaForPrivacyLossDistribution(0.0)
	if !equalWithError(0.1, divergence, 0.0001) {
		t.Errorf(
			"Incorrect result of getDeltaForPrivacyLossDistribution: expected divergence value to be %f got %f",
			0.1, divergence)
	}
}

func TestNextFastLen(t *testing.T) {
	cases := []struct {
		n        int
		expected int
	}{
		{-5, 1},
		{0, 1},
		{1, 1},
		{2, 2},
		{7, 8},
		{11, 12},
		{13, 15},
		{87, 90},
		{97, 100},
		{1025, 1080},
		{3125, 3125},
		{3126, 3200},
		{3149281, 3200000}, // Factor count for 3188646 is 14 (one 2, thirteen 3s), which crashes NewFFT
	}
	for _, c := range cases {
		got, err := nextFastLen(c.n)
		if err != nil {
			t.Fatalf("nextFastLen(%d) returned unexpected error: %v", c.n, err)
		}
		if got != c.expected {
			t.Errorf("nextFastLen(%d) = %d, expected %d", c.n, got, c.expected)
		}
		if fourier.NewFFT(got) == nil {
			t.Errorf("fourier.NewFFT(%d) returned nil", got)
		}
	}

	if got, err := nextFastLen(maxFastFFTLength); err != nil || got != maxFastFFTLength {
		t.Errorf("nextFastLen(%d) = (%d, %v), expected (%d, nil)", maxFastFFTLength, got, err, maxFastFFTLength)
	}
	if _, err := nextFastLen(maxFastFFTLength + 1); err == nil {
		t.Errorf("nextFastLen(%d) expected error, got nil", maxFastFFTLength+1)
	}
}

func TestLogSumExp(t *testing.T) {
	distr := []float64{0.1, 0.9}
	order := 1.0
	// 0.1*exp(0) + 0.9*exp(1) = 0.1 + 0.9*2.718281828 = 2.546453645
	expected := math.Log(0.1 + 0.9*math.Exp(1.0))
	if got := logSumExp(distr, order); !equalWithError(got, expected, 0.000001) {
		t.Errorf("logSumExp() = %f, expected %f", got, expected)
	}

	distr2 := []float64{0.0, 0.0}
	if got := logSumExp(distr2, order); !math.IsInf(got, -1) {
		t.Errorf("logSumExp() = %f, expected -Inf", got)
	}

	distr3 := []float64{0.5, 0.5}
	order3 := 1000.0 // math.Exp(1000) overflows naive float64 computation
	expected3 := 1000.0 + math.Log(0.5*math.Exp(-1000.0)+0.5)
	if got := logSumExp(distr3, order3); !equalWithError(got, expected3, 0.000001) {
		t.Errorf("logSumExp() = %f, expected %f", got, expected3)
	}
}

func TestConvolveHomogeneousDistributionsClampRegression(t *testing.T) {
	pmf := ProbabilityMassFunction{0: 1e-4, 44: 0.9998, 88: 1e-4}
	numTimes := uint64(2)
	truncatedMass := 1e-3
	_, err := convolveHomogeneousDistributions(pmf, numTimes, truncatedMass)
	if err != nil {
		t.Errorf("convolveHomogeneousDistributions returned error: %s", err.Error())
	}
}

func TestComputeTruncationValueBoundsForHomogeneousConvolutionZeroMass(t *testing.T) {
	lower, upper, err := computeTruncationValueBoundsForHomogeneousConvolution([]float64{0.0, 0.0}, 2, 1e-3)
	if err != nil {
		t.Fatalf("computeTruncationValueBoundsForHomogeneousConvolution returned unexpected error: %v", err)
	}
	if lower != 0 || upper != 2 {
		t.Errorf("computeTruncationValueBoundsForHomogeneousConvolution() = (%d, %d), expected (0, 2)", lower, upper)
	}
}

func TestComputeKConvolutionTruncationParamsEdgeCases(t *testing.T) {
	cases := []struct {
		name          string
		distrArray    []float64
		numTimes      uint64
		truncatedMass float64
		wantMin       int
		wantMax       int
		wantErr       bool
	}{
		{
			name:          "bound_overflows_to_inf",
			distrArray:    []float64{0.5, 0.5},
			numTimes:      3,
			truncatedMass: 1e-320,
			wantMin:       0,
			wantMax:       3,
		},
		{
			name:          "sub_unit_mass_at_index_0",
			distrArray:    []float64{1e-100, 0},
			numTimes:      3,
			truncatedMass: 1e-5,
			wantMin:       3,
			wantMax:       0,
		},
		{
			name:          "sub_unit_mass_at_index_1",
			distrArray:    []float64{0, 1e-100},
			numTimes:      3,
			truncatedMass: 1e-5,
			wantMin:       3,
			wantMax:       0,
		},
		{
			name:          "finite_bound_exceeding_max_int64",
			distrArray:    []float64{1e-100, 0},
			numTimes:      math.MaxInt64,
			truncatedMass: 1e-5,
			wantMin:       math.MaxInt64,
			wantMax:       0,
		},
		{
			name:          "max_possible_overflows_int",
			distrArray:    []float64{0.5, 0.25, 0.25},
			numTimes:      math.MaxInt,
			truncatedMass: 1e-5,
			wantErr:       true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			minBound, maxBound, err := computeTruncationValueBoundsForHomogeneousConvolution(tc.distrArray, tc.numTimes, tc.truncatedMass)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("computeTruncationValueBoundsForHomogeneousConvolution(%v, %d, %g) expected error, got (%d, %d, nil)",
						tc.distrArray, tc.numTimes, tc.truncatedMass, minBound, maxBound)
				}
				return
			}
			if err != nil {
				t.Fatalf("computeTruncationValueBoundsForHomogeneousConvolution(%v, %d, %g) returned unexpected error: %v",
					tc.distrArray, tc.numTimes, tc.truncatedMass, err)
			}
			if minBound != tc.wantMin || maxBound != tc.wantMax {
				t.Errorf("computeTruncationValueBoundsForHomogeneousConvolution(%v, %d, %g) = (%d, %d), expected (%d, %d)",
					tc.distrArray, tc.numTimes, tc.truncatedMass, minBound, maxBound, tc.wantMin, tc.wantMax)
			}
		})
	}
}

func TestConvolveEmptyAndTinyMassDistributions(t *testing.T) {
	t.Run("homogeneous_empty_pmf", func(t *testing.T) {
		got, err := convolveHomogeneousDistributions(ProbabilityMassFunction{}, 3, 1e-5)
		if err != nil {
			t.Fatalf("convolveHomogeneousDistributions returned unexpected error for empty PMF: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("Expected empty PMF for homogeneous convolution of empty PMF, got %v", got)
		}
	})

	t.Run("homogeneous_single_point_tiny_mass", func(t *testing.T) {
		got, err := convolveHomogeneousDistributions(ProbabilityMassFunction{1: 1e-100}, 3, 1e-5)
		if err != nil {
			t.Fatalf("convolveHomogeneousDistributions returned unexpected error for tiny mass PMF: %v", err)
		}
		want := ProbabilityMassFunction{3: 1e-300}
		if !deepEqualWithError(want, got, 1e-305) {
			t.Errorf("Expected %v for homogeneous convolution of tiny mass PMF, got %v", want, got)
		}
	})

	t.Run("homogeneous_multi_point_tiny_mass_truncated_to_empty", func(t *testing.T) {
		got, err := convolveHomogeneousDistributions(ProbabilityMassFunction{0: 1e-100, 1: 1e-100}, 3, 1e-5)
		if err != nil {
			t.Fatalf("convolveHomogeneousDistributions returned unexpected error when all mass is truncated: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("Expected empty PMF when all mass is truncated, got %v", got)
		}
	})

	t.Run("heterogeneous_empty_pmf1", func(t *testing.T) {
		got, truncated, err := convolveHeterogeneousDistributions(ProbabilityMassFunction{}, ProbabilityMassFunction{0: 1.0}, 0)
		if err != nil || len(got) != 0 || truncated != 0 {
			t.Errorf("Expected empty PMF, 0 truncated mass, and nil error when pmf1 is empty, got (%v, %f, %v)", got, truncated, err)
		}
	})

	t.Run("heterogeneous_empty_pmf2", func(t *testing.T) {
		got, truncated, err := convolveHeterogeneousDistributions(ProbabilityMassFunction{0: 1.0}, ProbabilityMassFunction{}, 0)
		if err != nil || len(got) != 0 || truncated != 0 {
			t.Errorf("Expected empty PMF, 0 truncated mass, and nil error when pmf2 is empty, got (%v, %f, %v)", got, truncated, err)
		}
	})
}
