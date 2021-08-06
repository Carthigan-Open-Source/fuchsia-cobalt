// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package privacy

import (
	"math"
	"testing"
)

// equalWithError compares whether two values are at most error apart
func equalWithError(value1, value2, error float64) bool {
	return math.Abs(value1-value2) <= error
}

// deepEqualWithError compares two maps that define distributions
// such that for each value corresponding probabilities are compared up to additive error, defined by error parameter.
func deepEqualWithError(distr1, distr2 ProbabilityMassFunction, error float64) bool {
	for key, value := range distr1 {
		if math.Abs(value-distr2[key]) > error {
			return false
		}
	}
	for key, value := range distr2 {
		if math.Abs(value-distr1[key]) > error {
			return false
		}
	}
	return true
}

func TestConvolutionOfPair(t *testing.T) {
	distr1 := make(ProbabilityMassFunction)
	distr1[0.0] = 1
	distr1[1.0] = 0
	distr1[2.0] = 0
	distr2 := make(ProbabilityMassFunction)
	distr2[0.0] = 0
	distr2[1.0] = 1
	distr2[2.0] = 1
	result, err := convolveHeterogeneousDistributions(distr1, distr2, 0)
	if err != nil {
		t.Errorf("ConvolveHeterogeneousDistributions returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[0.0] = 0.0
	expectedDistr[1.0] = 1.0
	expectedDistr[2.0] = 1.0
	expectedDistr[3.0] = 0.0
	expectedDistr[4.0] = 0.0

	if !deepEqualWithError(expectedDistr, result, 0.00001) {
		t.Errorf("Incorrect result of convolution of a pair of distributions: expected %v, got %v", expectedDistr, result)
	}
}

func TestConvolve1Time(t *testing.T) {
	distr1 := make(ProbabilityMassFunction)
	distr1[0.0] = 1
	distr1[1.0] = 0
	result, err := convolveHomogeneousDistributions(distr1, 1, 0)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[0.0] = 1.0
	expectedDistr[1.0] = 0.0
	if !deepEqualWithError(expectedDistr, result, 0.00001) {
		t.Errorf("Incorrect result of 1 convolution computation: expected %v, got %v", expectedDistr, result)
	}
}

func TestConvolve3Times(t *testing.T) {
	distr1 := make(ProbabilityMassFunction)
	distr1[0.0] = 1
	distr1[1.0] = 0
	distr1[2.0] = 2
	result, err := convolveHomogeneousDistributions(distr1, 3, 1e-5)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[0] = 1
	expectedDistr[2] = 6
	expectedDistr[4] = 12
	expectedDistr[6] = 8

	if !deepEqualWithError(expectedDistr, result, 1e-10) {
		t.Errorf("Incorrect result of 3-convolution computation: expected %v, got %v", expectedDistr, result)
	}
}

func TestConvolve1000Times(t *testing.T) {
	distr1 := make(ProbabilityMassFunction)
	distr1[1.0] = 1
	result, err := convolveHomogeneousDistributions(distr1, 1000, 1e-5)
	if err != nil {
		t.Errorf("ConvolveHomogeneousDistributions returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[1000] = 1

	if !deepEqualWithError(expectedDistr, result, 1e-10) {
		t.Errorf("Incorrect result of 3-convolution computation: expected %v, got %v", expectedDistr, result)
	}
}

func TestComputeKConvolutionTruncationParams(t *testing.T) {
	distrArray := make([]float64, 3)
	distrArray[0] = 0.1
	distrArray[1] = 0.4
	distrArray[2] = 0.5
	minBound, maxBound := computeTruncationValueBoundsForHomogeneousConvolution(distrArray, 3, 0.5)
	if minBound != 2.0 || maxBound != 6.0 {
		t.Errorf("Incorrect result of computation truncation parameters for KConvolution: expected 2.0 and 6.0, got %d and %d", minBound, maxBound)
	}
}

func TestRescaleFFTArray(t *testing.T) {
	distr := make([]float64, 2)
	distr[0] = 3
	distr[1] = 2
	result := rescaleFFTArray(distr)
	if result[0] != 1.5 || result[1] != 1 {
		t.Errorf("Incorrect result of rescaling of a distribution: expected [0:1.5 1:1], got %v", result)
	}
}

func TestGeneratePLDZeroInfiniteMass(t *testing.T) {
	distrUpper := make(ProbabilityMassFunction)
	distrUpper[1.0] = 0.2
	distrUpper[2.0] = 0.8
	distrLower := make(ProbabilityMassFunction)
	distrLower[1.0] = 0.5
	distrLower[2.0] = 0.5
	result := generatePLD(distrUpper, distrLower, -50, 1e-4, true)
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[-9162.0] = 0.2
	expectedDistr[4701.0] = 0.8
	if !deepEqualWithError(expectedDistr, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedDistr, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDOptimistic(t *testing.T) {
	distrUpper := make(ProbabilityMassFunction)
	distrUpper[1.0] = 0.6
	distrUpper[2.0] = 0.4
	distrLower := make(ProbabilityMassFunction)
	distrLower[1.0] = 0.5
	distrLower[2.0] = 0.5
	result := generatePLD(distrUpper, distrLower, -0.55, 1e-4, false)
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[1823] = 0.6
	if !deepEqualWithError(expectedDistr, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedDistr, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDSmallandLargeDiscretization(t *testing.T) {
	distrUpper := make(ProbabilityMassFunction)
	distrUpper[1.0] = 0.7
	distrUpper[2.0] = 0.3
	distrLower := make(ProbabilityMassFunction)
	distrLower[1.0] = 0.5
	distrLower[2.0] = 0.5
	result := generatePLD(distrUpper, distrLower, -0.55, 1e-6, false)
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[336472] = 0.7
	if !deepEqualWithError(expectedDistr, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedDistr, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
	result = generatePLD(distrUpper, distrLower, -0.55, 1e-2, false)
	expectedDistr = make(ProbabilityMassFunction)
	expectedDistr[33] = 0.7
	if !deepEqualWithError(expectedDistr, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedDistr, result.pmf)
	}
	if result.infiniteMass != 0.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestGenerateEmptyPLD(t *testing.T) {
	distrUpper := make(ProbabilityMassFunction)
	distrUpper[1.0] = 1.0
	distrLower := make(ProbabilityMassFunction)
	distrLower[2.0] = 0.5
	distrLower[4.0] = 0.5
	result := generatePLD(distrUpper, distrLower, -50.0, 1e-4, true)
	if len(result.pmf) != 0 {
		t.Errorf("Incorrect result of PLD generation: expected empty distribution got %v", result.pmf)
	}
	if result.infiniteMass != 1.0 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 1.0 got %f", result.infiniteMass)
	}
}

func TestGeneratePLDNonzeroInfiniteMass(t *testing.T) {
	distrUpper := make(ProbabilityMassFunction)
	distrUpper[1.0] = 0.6
	distrUpper[2.0] = 0.4
	distrLower := make(ProbabilityMassFunction)
	distrLower[1.0] = 0.5
	distrLower[3.0] = 0.5
	result := generatePLD(distrUpper, distrLower, -50, 1e-4, true)
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[1824.0] = 0.6
	if !deepEqualWithError(expectedDistr, result.pmf, 0.00001) {
		t.Errorf("Incorrect result of PLD generation: expected %v got %v", expectedDistr, result.pmf)
	}
	if result.infiniteMass != 0.4 {
		t.Errorf("Incorrect result of PLD generation: expected infinite mass 0.0 got %f", result.infiniteMass)
	}
}

func TestComposePLDs(t *testing.T) {
	pmf1 := make(ProbabilityMassFunction)
	pmf1[0] = 0.05
	pmf1[1] = 0.7
	pmf1[2] = 0.15
	infMass1 := 0.1
	pmf2 := make(ProbabilityMassFunction)
	pmf2[0] = 0.2
	pmf2[1] = 0.65
	pmf2[2] = 0.1
	infMass2 := 0.05
	pld1 := PrivacyLossDistribution{
		discretization:        0.01,
		infiniteMass:          infMass1,
		pmf:                   pmf1,
		pessimisticEstimation: true}
	pld2 := PrivacyLossDistribution{
		discretization:        0.01,
		infiniteMass:          infMass2,
		pmf:                   pmf2,
		pessimisticEstimation: true}
	result, err := composeHeterogeneousPLD(&pld1, &pld2, 0.005)
	if err != nil {
		t.Errorf("ComposeHeterogeneousPLD returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[0] = 0.01
	expectedDistr[1] = 0.17
	expectedDistr[2] = 0.49
	expectedDistr[3] = 0.17
	expectedDistr[4] = 0.01
	if !deepEqualWithError(expectedDistr, result.pmf, 0.005) {
		t.Errorf("Incorrect result of PLD product: expected %v got %v", expectedDistr, result.pmf)
	}
	if !equalWithError(result.infiniteMass, 0.15, 0.0001) {
		t.Errorf("Incorrect result of PLD product: expected infinite mass 0.15 got %f", result.infiniteMass)
	}
}

func TestComposePLDWithDifferentDiscretization(t *testing.T) {
	pmf1 := make(ProbabilityMassFunction)
	pmf1[0] = 0.3
	pmf1[1] = 0.7
	pmf2 := make(ProbabilityMassFunction)
	pmf2[0] = 0.2
	pmf2[2] = 0.8
	pld1 := PrivacyLossDistribution{
		discretization:        0.01,
		infiniteMass:          0.0,
		pmf:                   pmf1,
		pessimisticEstimation: true}
	pld2 := PrivacyLossDistribution{
		discretization:        0.0001,
		infiniteMass:          0.0,
		pmf:                   pmf2,
		pessimisticEstimation: true}
	_, err := composeHeterogeneousPLD(&pld1, &pld2, 0.005)
	if err == nil {
		t.Errorf("ComposeHeterogeneousPLD didn't return an error while composing PLDs with distinct discretization")
	}
}

func TestSelfCompositionWithTailTruncation(t *testing.T) {
	pmf := make(ProbabilityMassFunction)
	pmf[0] = 0.05
	pmf[1] = 0.7
	pmf[2] = 0.15
	infMass := 0.1
	pld := PrivacyLossDistribution{
		discretization:        0.1,
		infiniteMass:          infMass,
		pmf:                   pmf,
		pessimisticEstimation: true}
	tailTruncation := 0.001
	result, err := composeHomogeneousPLD(&pld, 4, tailTruncation)
	if err != nil {
		t.Errorf("ComposeHomogeneousPLD returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[1] = 0.00035
	expectedDistr[2] = 0.007425
	expectedDistr[3] = 0.07175
	expectedDistr[4] = 0.284538
	expectedDistr[5] = 0.21525
	expectedDistr[6] = 0.066825
	expectedDistr[7] = 0.00945
	expectedDistr[8] = 0.000506
	if !deepEqualWithError(expectedDistr, result.pmf, 1e-5) {
		t.Errorf("Incorrect result of PLD self-composition with tail-mass truncation: expected %v, got %v", expectedDistr, result.pmf)
	}
	if !equalWithError(0.3439+tailTruncation, result.infiniteMass, 0.00001) {
		t.Errorf("Incorrect result of PLD self-composition with tail-mass truncation: expected infinite mass %f got %f", 0.1+tailTruncation, result.infiniteMass)
	}
}

func TestPLDSelfComposition(t *testing.T) {
	pmf := make(ProbabilityMassFunction)
	pmf[0] = 0.05
	pmf[1] = 0.7
	pmf[2] = 0.15
	infMass := 0.1
	pld := PrivacyLossDistribution{
		discretization:        0.1,
		infiniteMass:          infMass,
		pmf:                   pmf,
		pessimisticEstimation: true}
	result, err := composeHomogeneousPLD(&pld, 4, 0)
	if err != nil {
		t.Errorf("ComposeHomogeneousPLD returned error: %s", err.Error())
	}
	expectedDistr := make(ProbabilityMassFunction)
	expectedDistr[0] = 0.000006
	expectedDistr[1] = 0.00035
	expectedDistr[2] = 0.007425
	expectedDistr[3] = 0.07175
	expectedDistr[4] = 0.284538
	expectedDistr[5] = 0.21525
	expectedDistr[6] = 0.066825
	expectedDistr[7] = 0.00945
	expectedDistr[8] = 0.000506

	if !deepEqualWithError(expectedDistr, result.pmf, 1e-5) {
		t.Errorf("Incorrect result of PLD self-composition: expected %v, got %v", expectedDistr, result.pmf)
	}
	if !equalWithError(0.3439, result.infiniteMass, 0.0001) {
		t.Errorf("Incorrect result of PLD self-composition: expected infinite mass %f got %f", 0.3439, result.infiniteMass)
	}
}

func TestGetDeltaForPrivacyLossDistribution(t *testing.T) {
	pmf := make(ProbabilityMassFunction)
	pmf[1824] = 0.6
	pmf[-2231] = 0.4
	infMass := 0.0

	pld := PrivacyLossDistribution{
		discretization:        0.0001,
		infiniteMass:          infMass,
		pmf:                   pmf,
		pessimisticEstimation: false}

	divergence := pld.getDeltaForPrivacyLossDistribution(0.0)
	if !equalWithError(0.1, divergence, 0.0001) {
		t.Errorf("Incorrect result of getDeltaForPrivacyLossDistribution: expected divergence value to be %f got %f", 0.1, divergence)
	}
}
