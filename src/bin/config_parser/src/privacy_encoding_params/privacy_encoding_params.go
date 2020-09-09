// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package privacy_encoding_params

import (
	"config"
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"
)

// The parameters which the PrivacyEncoder needs in order to encode observations for a report.
// The config parser will copy these values into the ReportDefinition for the corresponding report.
type PrivacyEncodingParams struct {
	ProbBitFlip    float64
	NumIndexPoints uint32
}

// Constants needed in order to map the PrivacyLevel of a report to a PrivacyEncodingParams.
type privacyConstants struct {
	// The target shuffled epsilon corresponding to each Cobalt PrivacyLevel.
	epsilonForPrivacyLevel map[config.ReportDefinition_PrivacyLevel]float64
	// The estimated population size.
	population uint64
}

// The key used to look up the PrivacyEncodingParams for a given report from a precomputed table.
// These values are derived from the ReportDefinition and a privacyConstants.
type paramsMapKey struct {
	epsilon    float64
	population uint64
	sparsity   uint64
}

// A container for the sets of values which may appear in a paramsMapKey.
// Each list should be sorted in increasing order.
type paramsKeyLists struct {
	epsilons    []float64
	populations []uint64
	sparsities  []uint64
}

// Maintains a lookup table |paramMap| mapping paramsMapKeys to PrivacyEncodingParams.
// Given a ReportDefinition, finds the best-match key and returns the corresponding PrivacyEncodingParams.
type PrivacyEncodingParamsCalculator struct {
	constants privacyConstants
	// The lookup table.
	paramMap map[paramsMapKey]PrivacyEncodingParams
	// The epsilon values, population sizes, and sparsities which are mapped in |paramMap|.
	// Any element of the cross product of the lists in |mapped| should be a valid key of |paramMap|.
	mapped paramsKeyLists
}

// Public factory method for creating a PrivacyEncodingParamsCalculator from records stored in CSV files.
//
// The file at |epsilonPath| should contain records of form {privacyLevel,epsilon} where |privacyLevel| is the
// enum value of a nontrivial privacy level.
//
// The file at |populationPath| should contain just one integer, the estimated population size.
//
// The file at |paramPath| should contain records of form {epsilon, population, sparsity, prob_bit_flip, num_index_points}.
func NewPrivacyEncodingParamsCalculator(epsilonPath string, populationPath string, paramPath string) (calc *PrivacyEncodingParamsCalculator, err error) {
	epsilonRecords, err := readFromCsvFile(epsilonPath)
	if err != nil {
		return calc, err
	}

	populationRecords, err := readFromCsvFile(populationPath)
	if err != nil {
		return calc, err
	}

	paramRecords, err := readFromCsvFile(paramPath)
	if err != nil {
		return calc, err
	}

	return newPrivacyEncodingParamsCalculatorFromRecords(epsilonRecords, populationRecords, paramRecords)
}

// Private factory method for creating a PrivacyEncodingParamsCalculator.
// See the public factory method for the expected format of each record.
func newPrivacyEncodingParamsCalculatorFromRecords(epsilonRecords [][]string, populationRecords [][]string, paramRecords [][]string) (calc *PrivacyEncodingParamsCalculator, err error) {
	epsilons, err := parseEpsilonsFromRecords(epsilonRecords)
	if err != nil {
		return calc, err
	}

	population, err := parsePopulationFromRecords(populationRecords)
	if err != nil {
		return calc, err
	}

	pc := privacyConstants{epsilonForPrivacyLevel: epsilons, population: population}

	m, lists, err := mapPrivacyEncodingParams(paramRecords)
	if err != nil {
		return calc, err
	}

	return &PrivacyEncodingParamsCalculator{constants: pc, paramMap: m, mapped: lists}, nil
}

// Reads in records from a csv file.
func readFromCsvFile(path string) (records [][]string, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return records, err
	}

	if !info.Mode().IsRegular() {
		return records, fmt.Errorf("%v is not a file.", path)
	}

	f, err := os.Open(path)
	if err != nil {
		return records, err
	}

	file_reader := csv.NewReader(f)
	records, err = file_reader.ReadAll()
	if err != nil {
		return records, err
	}

	return records, nil
}

// Parses each record into a key-value pair (privacyLevel, epsilon) and returns a map of the pairs.
func parseEpsilonsFromRecords(records [][]string) (epsilons map[config.ReportDefinition_PrivacyLevel]float64, err error) {
	epsilons = make(map[config.ReportDefinition_PrivacyLevel]float64)

	for _, record := range records {
		if len(record) != 2 {
			return epsilons, fmt.Errorf("Wrong record size: %d. Expected 2", len(record))
		}

		privacyLevel, err := strconv.ParseInt(record[0], 10, 32)
		if err != nil {
			return epsilons, err
		}

		epsilon, err := strconv.ParseFloat(record[1], 64)
		if err != nil {
			return epsilons, err
		}

		epsilons[config.ReportDefinition_PrivacyLevel(privacyLevel)] = epsilon
	}

	return epsilons, nil
}

// Expects |records| to contain 1 element consisting of 1 integer, the estimated population size.
func parsePopulationFromRecords(records [][]string) (population uint64, err error) {
	if len(records) != 1 {
		return population, fmt.Errorf("Wrong number of records: %d. Expected 1", len(records))
	}

	if len(records[0]) != 1 {
		return population, fmt.Errorf("Wrong record size: %d. Expected 1", len(records[0]))
	}

	population, err = strconv.ParseUint(records[0][0], 10, 64)
	if err != nil {
		return population, err
	}

	return population, nil
}

// Parses |records| and returns a lookup table |m| mapping paramsMapKeys to PrivacyEncodingParams.
// Also returns a paramsKeyLists containing lists of the mapped epsilons, population sizes, and sparsities,
// with each list sorted in increasing order.
func mapPrivacyEncodingParams(records [][]string) (m map[paramsMapKey]PrivacyEncodingParams, lists paramsKeyLists, err error) {
	m = make(map[paramsMapKey]PrivacyEncodingParams)

	epsilons := make(map[float64]bool)
	populations := make(map[uint64]bool)
	sparsities := make(map[uint64]bool)

	for _, record := range records {
		key, params, err := parsePrivacyEncodingRecord(record)
		if err != nil {
			return m, lists, err
		}
		m[key] = params

		epsilons[key.epsilon] = true
		populations[key.population] = true
		sparsities[key.sparsity] = true
	}

	lists = paramsKeyLists{}
	sortAndStoreKeysFloat64(epsilons, &lists.epsilons)
	sortAndStoreKeysUint64(populations, &lists.populations)
	sortAndStoreKeysUint64(sparsities, &lists.sparsities)

	return m, lists, nil
}

// Parses a record into a paramsMapKey and a PrivacyEncodingParams. The expected format of a record is:
// {epsilon, population, sparsity, prob_bit_flip, num_index_points}
func parsePrivacyEncodingRecord(record []string) (key paramsMapKey, params PrivacyEncodingParams, err error) {
	if len(record) != 5 {
		return key, params, fmt.Errorf("Wrong record size: %d", len(record))
	}
	epsilon, err := strconv.ParseFloat(record[0], 64)
	if err != nil {
		return key, params, err
	}
	population, err := strconv.ParseUint(record[1], 10, 64)
	if err != nil {
		return key, params, err
	}
	sparsity, err := strconv.ParseUint(record[2], 10, 64)
	if err != nil {
		return key, params, err
	}
	ProbBitFlip, err := strconv.ParseFloat(record[3], 64)
	if err != nil {
		return key, params, err
	}
	NumIndexPoints, err := strconv.ParseUint(record[4], 10, 32)
	if err != nil {
		return key, params, err
	}
	key.epsilon = epsilon
	key.population = population
	key.sparsity = sparsity

	params.ProbBitFlip = ProbBitFlip
	params.NumIndexPoints = uint32(NumIndexPoints)

	return key, params, nil
}

// Extracts the keys from |m|, sorts them in increasing order, and stores them in |vals|.
func sortAndStoreKeysFloat64(m map[float64]bool, vals *[]float64) {
	*vals = make([]float64, 0, len(m))
	for key, _ := range m {
		*vals = append(*vals, key)
	}
	sort.Float64s(*vals)
}

// Extracts the keys from |m|, sorts them in increasing order, and stores them in |vals|.
func sortAndStoreKeysUint64(m map[uint64]bool, vals *[]uint64) {
	*vals = make([]uint64, 0, len(m))
	for key, _ := range m {
		*vals = append(*vals, key)
	}
	sort.Slice(*vals, func(i, j int) bool { return (*vals)[i] < (*vals)[j] })
}

// Given a |metric| and |report|, looks up the corresponding PrivacyEncodingParams from |calc|'s paramMap.
//
// If paramMap does not have a key which exactly matches the values drawn from |metric|, |report|, and |calc.constants|,
// then parameters are returned for the closest key which provides at least as much privacy as is required by
// |report|'s PrivacyLevel. See getBestMappedKey for more details.
func (calc *PrivacyEncodingParamsCalculator) GetPrivacyEncodingParamsForReport(metric *config.MetricDefinition, report *config.ReportDefinition) (params PrivacyEncodingParams, err error) {
	epsilon, ok := calc.constants.epsilonForPrivacyLevel[report.PrivacyLevel]
	if !ok {
		return params, fmt.Errorf("No epsilon found for privacy level: %v", report.PrivacyLevel)
	}

	sparsity, err := getSparsityForReport(metric, report)
	if err != nil {
		return params, err
	}

	return calc.GetPrivacyEncodingParams(epsilon, calc.constants.population, sparsity)
}

// Given an |epsilon|, |population|, and |sparsity|, looks up the corresponding PrivacyEncodingParams from |calc|'s paramMap.
//
// If paramMap does not have a key which exactly matches the tuple (|epsilon|, |population|, |sparsity|),
// then parameters are returned for the closest key which provides |epsilon|-differential privacy (in the shuffled model) or better.
// See getBestMappedKey for more details.
func (calc *PrivacyEncodingParamsCalculator) GetPrivacyEncodingParams(epsilon float64, population uint64, sparsity uint64) (params PrivacyEncodingParams, err error) {
	key, err := getBestMappedKey(epsilon, population, sparsity, &calc.mapped)
	if err != nil {
		return params, err
	}

	params, ok := calc.paramMap[key]
	if !ok {
		return params, fmt.Errorf("No params found for key: (epsilon=%f, population=%d, sparsity=%d)", key.epsilon, key.population, key.sparsity)
	}

	return calc.paramMap[key], nil
}

// Compute the sparsity for a given |metric| and |report|.
// TODO(pesk, azani) This is mostly a placeholder for now. Add cases for all Cobalt 1.1 report types.
func getSparsityForReport(metric *config.MetricDefinition, report *config.ReportDefinition) (sparsity uint64, err error) {
	switch report.ReportType {
	case config.ReportDefinition_UNIQUE_DEVICE_COUNTS:
		switch report.LocalAggregationProcedure {
		case config.ReportDefinition_SELECT_FIRST:
			sparsity = 1
		case config.ReportDefinition_SELECT_MOST_COMMON:
			sparsity = 1
		case config.ReportDefinition_AT_LEAST_ONCE:
			sparsity = metric.EventCodeBufferMax
		default:
			return sparsity, fmt.Errorf("Unexpected LocalAggregationProcedure %v", report.LocalAggregationProcedure)
		}
	default:
		return sparsity, fmt.Errorf("Unsupported report type %v", report.ReportType)
	}
	return sparsity, nil
}

// Returns the paramsMapKey{e, p, s} with the following properties:
// - |e| is the greatest mapped epsilon value which is *less than or equal* to |epsilon|
// - |p| is the greatest mapped population value which is *less than or equal to* |population|
// - |s| is the least mapped sparsity value which is *greater than or equal to* |sparsity|
// or returns an error if this is not possible (e.g. |epsilon| is smaller than all mapped epsilon values).
//
// This ensures that the returned parameters will provide |epsilon| (shuffled) differential privacy, or better.
func getBestMappedKey(epsilon float64, population uint64, sparsity uint64, mapped *paramsKeyLists) (key paramsMapKey, err error) {
	e, err := mapped.getBestMappedEpsilon(epsilon)
	if err != nil {
		return key, err
	}

	p, err := mapped.getBestMappedPopulation(population)
	if err != nil {
		return key, err
	}

	s, err := mapped.getBestMappedSparsity(sparsity)
	if err != nil {
		return key, err
	}

	return paramsMapKey{e, p, s}, nil
}

// If |epsilon| is smaller than the least epsilon value in |lists|, returns a non-nil error.
// Otherwise, the returned |mappedEpsilon| is the greatest epsilon value in |lists| which is less than or equal to |epsilon|.
func (lists *paramsKeyLists) getBestMappedEpsilon(epsilon float64) (mappedEpsilon float64, err error) {
	if len(lists.epsilons) == 0 {
		return mappedEpsilon, fmt.Errorf("List of mapped epsilon values is empty")
	}
	i := sort.Search(len(lists.epsilons), func(i int) bool { return lists.epsilons[i] > epsilon })

	if i > 0 {
		return lists.epsilons[i-1], nil
	} else {
		return mappedEpsilon, fmt.Errorf("Input epsilon %v is outside the valid range", epsilon)
	}
}

// If |population| is smaller than the least population value in |lists|, returns a non-nil error.
// Otherwise, the returned |mappedPopulation| is the greatest population value in |lists| which is less than or equal to |population|.
func (lists *paramsKeyLists) getBestMappedPopulation(population uint64) (mappedPopulation uint64, err error) {
	if len(lists.populations) == 0 {
		return mappedPopulation, fmt.Errorf("List of mapped population values is empty")
	}
	i := sort.Search(len(lists.populations), func(i int) bool { return lists.populations[i] > population })

	if i > 0 {
		return lists.populations[i-1], nil
	} else {
		return mappedPopulation, fmt.Errorf("Input population %v is outside the valid range", population)
	}
}

// If |sparsity| is larger than the greatest sparsity value in |lists|, returns a non-nil error.
// Otherwise, the returned |mappedSparsity| is the least sparsity value in |lists| which is greater than or equal to |sparsity|.
func (lists *paramsKeyLists) getBestMappedSparsity(sparsity uint64) (mappedSparsity uint64, err error) {
	if len(lists.sparsities) == 0 {
		return mappedSparsity, fmt.Errorf("List of mapped sparsity values is empty")
	}
	i := sort.Search(len(lists.sparsities), func(i int) bool { return lists.sparsities[i] >= sparsity })

	if i < len(lists.sparsities) {
		return lists.sparsities[i], nil
	} else {
		return mappedSparsity, fmt.Errorf("Input sparsity %v is outside the valid range", sparsity)
	}
}
