// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// Package privacy contains methods for computing privacy encoding parameters and error of the privacy encoding.
package privacy

import (
	"fmt"
	"gonum.org/v1/gonum/dsp/fourier"
	"math"
	"math/cmplx"
)

// ProbabilityMassFunction represents a mass function of a discrete probability distribution
type ProbabilityMassFunction map[float64]float64

// PrivacyLossDistribution represents a privacy loss distribution defined by probability mass function that is
// discretized to intervals defined by discretization parameter.
type PrivacyLossDistribution struct {
	pmf ProbabilityMassFunction
	// infiniteMass aggregates probability of getting a value Inf in PMF of this PLD.
	infiniteMass   float64
	discretization float64
	// Estimation can be optimistic: then we may underestimate probabilities of some values in PLD,
	// or pessimistic: then we always overestimate mass of the values in PLD.
	// For more details see Section 2.1 in https://github.com/google/differential-privacy/blob/main/common_docs/Privacy_Loss_Distributions.pdf.
	pessimisticEstimation bool
}

type shiftedDistribution struct {
	array []float64
	shift float64
}

func (pld *PrivacyLossDistribution) getPLDDiscretization() float64 {
	return pld.discretization
}

func (pld *PrivacyLossDistribution) getPLDInfiniteMass() float64 {
	return pld.infiniteMass
}

func (pld *PrivacyLossDistribution) getPLDPessimisticEstimate() bool {
	return pld.pessimisticEstimation
}

func (pld *PrivacyLossDistribution) getPLDPmf() ProbabilityMassFunction {
	return pld.pmf
}

// computeTruncationValueBounds for an input array and truncation mass computes indices of the arrays
// such that all values outside of these boundaries (with indices strictly smaller minBound and strictly greater than maxBound)
// correspond to tail-values in a distribution with a mass that sum up to at most truncatedMass value for each distribution tails.
// This truncation computation is used in a computation of convolution of a pair of distributions.
// Note, that this function can return minBound = len(distrArr) and maxBound = -1 (then we need to truncate all elements).
func computeTruncationValueBounds(distrArray []float64, truncatedMass float64) (int, int) {
	var maxBound int
	sum := 0.0
	minBound := 0
	for minBound = 0; minBound < len(distrArray); minBound++ {
		if (sum + distrArray[minBound]) <= truncatedMass {
			sum += distrArray[minBound]
		} else {
			break
		}
	}

	sum = 0
	for maxBound = len(distrArray) - 1; maxBound >= 0; maxBound-- {
		if (sum + distrArray[maxBound]) <= truncatedMass {
			sum += distrArray[maxBound]
		} else {
			break
		}
	}
	return minBound, maxBound
}

// maxKeyValue for an input PMF finds maximal value in the support of the distribution.
// The function returns 0 if the distribution is empty.
func maxKeyValue(distr ProbabilityMassFunction) float64 {
	if len(distr) == 0 {
		return 0
	}
	max := math.Inf(-1)
	for key := range distr {
		if key > max {
			max = key
		}
	}
	return max
}

// minKeyValue for an input PMF finds minimal value in the support of the distribution.
// The function returns 0 if the distribution is empty.
func minKeyValue(distr ProbabilityMassFunction) float64 {
	if len(distr) == 0 {
		return 0
	}
	min := math.MaxFloat64
	for key := range distr {
		if key < min {
			min = key
		}
	}
	return min
}

// rescaleDistribution for an input array divides all values in the array by the length of the array.
// Required for post-processing of FFT computations, as forward FFT followed by reverse FFT returns values multiplied by the size of the distribution (# elements in it)
func rescaleFFTArray(array []float64) []float64 {
	scale := float64(len(array))
	if scale == 0 {
		return array
	}
	result := make([]float64, len(array))
	for i, value := range array {
		result[i] = value / scale
	}
	return result
}

// convertMapToShiftedArray for an input PMF converts discretized key-value pairs to integer keys and shifts them so the minimal value has 0 index in the array.
// Array representation of the distribution is neccessary for applying FFT.
// If we have a distribution with only positive values, then this shifting makes the array smaller, hence makes the computation faster
func convertMapToShiftedArray(distr ProbabilityMassFunction, size int64) (shiftedDistribution, error) {
	if size < 0 || size > math.MaxInt32 {
		return shiftedDistribution{nil, 0.0}, fmt.Errorf("Size parameter for array is either too large or too small, golang cannot create a slice of this size: %d, for distribution: %v", size, distr)
	}
	array := make([]float64, size)
	shift := minKeyValue(distr)
	result := shiftedDistribution{array, shift}
	// minKey returns 0 for empty distributions, so we check in which of the two cases we are,
	// even though the loop after this checks on minKey=0 and empty distr will return the same result.
	if len(distr) == 0 {
		return result, nil
	}
	for key := range distr {
		index := int64(key - result.shift)
		if index >= size || index < 0 {
			return shiftedDistribution{nil, 0.0}, fmt.Errorf("Incorrect initial size estimation for converting distribution map to array, expected size at least %d, got index %d", size, index)
		}
		result.array[index] = distr[key]
	}
	return result, nil
}

// convolveHeterogeneousDistributions uses FFT to compute a convolution of two discrete distributions ((mu1 * mu2)(g) = \sum_{h in G} mu1(h)mu2(g-h)).
// Convolution computation is required for PLD computations: first we construct two PLDs, then, by the properties that PLD of a product is a convolution of PLDs
// compute a final PLD as a convolution of two PLDs
func convolveHeterogeneousDistributions(distr1, distr2 ProbabilityMassFunction, truncatedMass float64) (ProbabilityMassFunction, error) {
	// Compute final array length, so it will contain enough space for all coefficients for target discretization
	finalArrayLength := int64(math.Ceil(maxKeyValue(distr1) + maxKeyValue(distr2) + 2 - minKeyValue(distr1) - minKeyValue(distr2)))

	// As our input distribution is given as a map with float64 keys, and for applying FFT we need an array with integer indices
	// we discretize all keys and convert map to an array.
	// To get a smaller array we shift all values to the smallest value in each array.
	shiftedDistr1, err := convertMapToShiftedArray(distr1, finalArrayLength)
	if err != nil {
		return nil, err
	}

	shiftedDistr2, err := convertMapToShiftedArray(distr2, finalArrayLength)
	if err != nil {
		return nil, err
	}

	fft := fourier.NewFFT(int(finalArrayLength))

	// fourier library will panic if the size of the input array doesn't match the initial size NewFFT initiated with.
	if len(shiftedDistr1.array) != fft.Len() {
		return nil, fmt.Errorf("Incorrect size of the input array for the forward Fourier transform computation, it should equal the size set with NewFFT method")
	}
	coeff1 := fft.Coefficients(nil, shiftedDistr1.array)

	if len(shiftedDistr2.array) != fft.Len() {
		return nil, fmt.Errorf("Incorrect size of the input array for the forward Fourier transform computation, it should equal the size set with NewFFT method")
	}
	coeff2 := fft.Coefficients(nil, shiftedDistr2.array)

	// Compute convolution using Convolution Theorem
	for i := range coeff1 {
		coeff1[i] = coeff1[i] * coeff2[i]
	}

	// fourier library will panic if the size of the input array doesn't match the initial allocated size / 2 + 1.
	if len(coeff1) != int(fft.Len()/2+1) {
		return nil, fmt.Errorf("Incorrect size of the input array for the inverse Fourier transform computation, it should equal the size set with NewFFT method")
	}
	inverseFft := fft.Sequence(nil, coeff1)
	rescaledResultArray := rescaleFFTArray(inverseFft)

	// Compute distribution tails and then truncate corresponding values from the final distribution.
	minNotTruncatedValue, maxNotTruncatedValue := computeTruncationValueBounds(rescaledResultArray, truncatedMass)

	// Convert shifted discretized array to the original map
	resultDistr := make(ProbabilityMassFunction)
	for i := minNotTruncatedValue; i <= maxNotTruncatedValue; i++ {
		if rescaledResultArray[i] > 0 {
			resultDistr[float64(i)+shiftedDistr1.shift+shiftedDistr2.shift] = rescaledResultArray[i]
		}
	}
	return resultDistr, nil
}

// computeTruncationValueBoundsForHomogeneousConvolution for an input array and truncation mass computes indices of the array
// that correspond to tail-values in a distribution we get after convolving distrArray degree times.
// Tail mass we truncate for any of two tails is expected to be truncatedMass value divided by 2 with high probability.
// We use the bound (5) from the supplementary materials to compute these truncation bounds:
// https://github.com/google/differential-privacy/blob/main/common_docs/Privacy_Loss_Distributions.pdf
func computeTruncationValueBoundsForHomogeneousConvolution(distrArray []float64, degree uint64, truncatedMass float64) (int64, int64) {
	arraySize := len(distrArray)
	if arraySize == 0 {
		return 0, 0
	}
	if truncatedMass == 0 {
		return 0, int64(arraySize-1) * int64(degree)
	}
	upperBound := (float64(arraySize) - 1) * float64(degree)
	lowerBound := 0.0
	// TODO(b/195348085): Explain the choice of parameters in PLD library.
	for order := -20; order <= 20; order++ {
		if order == 0 {
			continue
		}
		rescaledOrder := float64(order) / float64(arraySize)
		// to compute moment-generating function we compute corresponding moment (expectation of e^{o*t})
		momentValue := 0.0
		for value, prob := range distrArray {
			momentValue += math.Exp(float64(value)*rescaledOrder) * prob
		}

		// compute bound from (5) in the supplementary material
		bound := (float64(degree)*math.Log(momentValue) + math.Log(2.0/truncatedMass)) / rescaledOrder
		if order > 0 {
			upperBound = math.Min(upperBound, math.Ceil(bound))
		} else if order < 0 {
			lowerBound = math.Max(lowerBound, math.Floor(bound))
		}
	}
	return int64(lowerBound), int64(upperBound)
}

// convolveHomogeneousDistributions for PMF and degree uses FFT to compute a convolution of this PMF with itself degree-times.
// Used to compute a PLD of mu^k, as it is a k-degree convolution of PLD of mu.
func convolveHomogeneousDistributions(distr ProbabilityMassFunction, degree uint64, truncatedMass float64) (ProbabilityMassFunction, error) {
	if degree == 0 {
		return nil, fmt.Errorf("Incorrect degree for homogeneous convolution: degree should be greater or equal 1")
	}
	tempArrayLength := int64(math.Ceil((maxKeyValue(distr) - minKeyValue(distr) + 1) * float64(degree)))

	// As our input distribution is given as a map with float64 keys, and for applying FFT we need an array with integer indices
	// we discretize all keys and convert map to an array.
	// Temporal array is used only to compute truncation bounds.
	tempDistr, err := convertMapToShiftedArray(distr, tempArrayLength)
	if err != nil {
		return nil, err
	}

	// K-times convolution can give us very large array, so, to avoid truncation in a postprocessing, we precompute truncation bounds
	// and compute values of FFT for part of the array
	minBound, maxBound := computeTruncationValueBoundsForHomogeneousConvolution(tempDistr.array, degree, truncatedMass)
	if minBound > maxBound {
		return nil, fmt.Errorf("Incorrect truncation bound for homogeneous convolution: minBound is greater than maxBound")
	}

	// Final array length defines how many Fourier coefficients we will compute.
	// It should be large enough to store distrArray (the initial array).
	finalArrayLength := int64(math.Ceil(math.Max(float64(maxBound-minBound+1), float64(maxKeyValue(distr)-minKeyValue(distr)+1)*float64(degree))))

	// As our input distribution is given as a map with float64 keys, and for applying FFT we need an array with integer indices,
	// we discretize all keys and convert map to an array.
	shiftedDistr, err := convertMapToShiftedArray(distr, finalArrayLength)
	if err != nil {
		return nil, err
	}

	fft := fourier.NewFFT(len(shiftedDistr.array))
	// fourier library will panic if the size of the input array doesn't match the initial size NewFFT initiated with.
	if len(shiftedDistr.array) != fft.Len() {
		return nil, fmt.Errorf("Incorrect size of the input array for the forward Fourier transform computation, it should equal the size set with NewFFT method")
	}
	coeff := fft.Coefficients(nil, shiftedDistr.array)

	for i := range coeff {
		coeff[i] = cmplx.Pow(coeff[i], complex(float64(degree), 0))
	}

	// fourier library will panic if the size of the input array doesn't match the initial allocated size / 2 + 1.
	if len(coeff) != int(fft.Len()/2+1) {
		return nil, fmt.Errorf("Incorrect size of the input array for the inverse Fourier transform computation, it should equal the size set with NewFFT method")
	}
	inverseFft := fft.Sequence(nil, coeff)
	// To normalize values after forward and inverse FFT we rescale all values by the length of the array
	rescaledResultArray := rescaleFFTArray(inverseFft)

	// For computing FFT we transformed map to shifted discretized array, now, to return a map, we reverse the transformation.
	resultDistr := make(ProbabilityMassFunction)
	for i := minBound; i <= maxBound; i++ {
		if rescaledResultArray[i-minBound] > 0 {
			resultDistr[float64(i)+float64(degree)*shiftedDistr.shift] = rescaledResultArray[i-minBound]
		}
	}
	return resultDistr, nil
}

// generatePLD for two PMFs generates a new privacy loss distribution (PLD) of two distributions
// Computed using a formula PLD_{D1/D2}(y) = \sum_{o: y = ln{D1(o)/D2(o)} D1(o).
// For more details see Section 2 in https://github.com/google/differential-privacy/blob/main/common_docs/Privacy_Loss_Distributions.pdf.
// We refer to upperDistr to be distribution in the numerator, and lowerDistr is distribution in the denominator.
func generatePLD(upperDistr, lowerDistr ProbabilityMassFunction, truncatedMass, discretization float64, pessimistic bool) *PrivacyLossDistribution {
	var infMass float64 = 0.0
	var roundedValue float64
	// If probability of output of upper_distr is non-zero, but it is zero for the lower distribution,
	// then log(upper_dist(O)/lower_distr(O))=inf.
	// Hence we need to add mass of upper_dist(O) to the infinite mass.
	pmf := make(ProbabilityMassFunction)
	for value, prob := range upperDistr {
		if prob > 0 && lowerDistr[value] == 0 {
			infMass += upperDistr[value]
		}
	}

	// Compute probability of non-infinite values in PLD.
	for value := range lowerDistr {
		if lowerDistr[value] != 0 && upperDistr[value] != 0 {
			// Values in the support of PLD are of the form ln{upperDistr(o)/lowerDistr(o)} for output o in support of upperDistr.
			loggedLowerMass := math.Log(lowerDistr[value])
			loggedUpperMass := math.Log(upperDistr[value])
			// Check that this value is large enough, so we should care about it in current estimation.
			// If it is small, but we compute pessimistic bound, we do not ignore this mass and add it to infinite mass.
			if loggedUpperMass > truncatedMass {
				plsValue := loggedUpperMass - loggedLowerMass
				pmf[plsValue] += upperDistr[value]
			} else if pessimistic {
				// For pessimistic estimate we want to account for any truncated mass. Here we account this mass as an infinite mass.
				// by increasing an infinity mass by probability of the truncated outcome.
				infMass += upperDistr[value]
			}
		}
	}

	// Discretizing floating point values to integers. Discretization serves two purposes: first, we use values in the distribution as indices of the array.
	// Array representation is necessary for computing FFT for fast convolution computations.
	// Secondly, if we have a distribution that has many distinct values that are close to each other
	// then the discretization will reduce the number of values in the PMF, hence will speed-up the computation with a cost of accuracy.
	roundedPmf := make(ProbabilityMassFunction)
	for value, prob := range pmf {
		// Depending on the optimistic or pessimistic estimate we round to floor or ceiling.
		// When we round the probability up, we overestimate a mass of values in PLD, otherwise we underestimate it.
		if pessimistic {
			roundedValue = math.Ceil(value / float64(discretization))
		} else {
			roundedValue = math.Floor(value / float64(discretization))
		}
		roundedPmf[roundedValue] += prob
	}

	pld := &PrivacyLossDistribution{
		discretization:        discretization,
		infiniteMass:          infMass,
		pmf:                   roundedPmf,
		pessimisticEstimation: pessimistic}

	return pld
}

// composeHomogeneousPLD computes PLD of a cross product of the same distributions based on PLD of the distributions
func composeHomogeneousPLD(pld *PrivacyLossDistribution, degree uint64, truncatedTailMass float64) (*PrivacyLossDistribution, error) {
	var pmf ProbabilityMassFunction
	var err error

	newInfiniteMass := 1 - math.Pow(1-pld.infiniteMass, float64(degree))

	// Currently truncation supported only for pessimistic bound computation
	if pld.pessimisticEstimation {
		pmf, err = convolveHomogeneousDistributions(pld.pmf, degree, truncatedTailMass)
		newInfiniteMass += truncatedTailMass
	} else {
		if truncatedTailMass != 0 {
			return nil, fmt.Errorf("Currently truncation for optimistic estimation is not supported")
		}
		pmf, err = convolveHomogeneousDistributions(pld.pmf, degree, 0.0)
	}

	if err != nil {
		return nil, err
	}

	resultPld := &PrivacyLossDistribution{
		discretization:        pld.discretization,
		infiniteMass:          newInfiniteMass,
		pmf:                   pmf,
		pessimisticEstimation: pld.pessimisticEstimation}

	return resultPld, nil
}

// composeHeterogeneousPLD compute PLD of a cross product of two distinct distributions based on PLDs of each of the distributions
func composeHeterogeneousPLD(pld1, pld2 *PrivacyLossDistribution, truncatedTailMass float64) (*PrivacyLossDistribution, error) {
	var pmf ProbabilityMassFunction
	var err error

	if pld1.discretization != pld2.discretization {
		return nil, fmt.Errorf("Composing PLDs with distinct discretization is not supported")
	}

	if pld1.pessimisticEstimation != pld2.pessimisticEstimation {
		return nil, fmt.Errorf("Composing PLDs with mixed estimation types (one is optimistic, other is pessimistic) is not supported")
	}

	// to compute a new infinite mass use a formula of a probability of two non-independent events
	newInfiniteMass := pld1.infiniteMass + pld2.infiniteMass - pld1.infiniteMass*pld2.infiniteMass
	if pld1.pessimisticEstimation {
		newInfiniteMass += truncatedTailMass
	}

	pmf, err = convolveHeterogeneousDistributions(pld1.pmf, pld2.pmf, truncatedTailMass)

	if err != nil {
		return nil, err
	}

	resultPld := &PrivacyLossDistribution{
		discretization:        pld1.discretization,
		infiniteMass:          newInfiniteMass,
		pmf:                   pmf,
		pessimisticEstimation: pld1.pessimisticEstimation}
	return resultPld, nil
}

// getDeltaForPrivacyLossDistribution computes a lower bound on a delta, such that all deltas greater than
// this bound + truncatedMass guarantee the corresponding algorithm satisfies (epsilon,delta)-DP.
// These computations are based on Observation 2 in supplementary material
// https://github.com/google/differential-privacy/blob/main/common_docs/Privacy_Loss_Distributions.pdf
func (pld *PrivacyLossDistribution) getDeltaForPrivacyLossDistribution(epsilon float64) float64 {
	divergence := pld.infiniteMass
	for value, prob := range pld.pmf {
		undiscrValue := value * pld.discretization
		// Following Observation 2 we consider only positive values of (1-e^{epsilon-undiscrValue})
		if undiscrValue > epsilon && prob > 0 {
			divergence += (1 - math.Exp(epsilon-undiscrValue)) * prob
		}
	}
	return divergence
}
