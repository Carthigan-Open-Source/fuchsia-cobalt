package config_parser

import (
	"config"
	"privacy"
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
	{"10.0", "10000", "1", "0.00017590634524822235", "20"},
	{"10.0", "20000", "1", "0.00013784877955913544", "22"},
	{"10.0", "10000", "2", "0.00047429557889699936", "15"},
	{"10.0", "20000", "2", "0.0002830149605870247", "17"},
	{"10.0", "10000", "10", "0.0008652620017528534", "12"},
	{"10.0", "20000", "10", "0.0004855785518884659", "15"},
}

// Test cases where the report's integer range size is largerer than the number of index
// points given by |testParamRecords|.
func TestPopulateParamsForReportLargeRange(t *testing.T) {
	var eventVectorBufferMax uint64 = 10
	var smallEventVectorBufferMax uint64 = 2
	var stringBufferMax uint32 = 1

	var minValue int64 = 0
	var maxValue int64 = 100
	var maxCount uint64 = 100

	occurrenceMetric := config.MetricDefinition{
		MetricName: "OccurrenceMetric",
		MetricType: config.MetricDefinition_OCCURRENCE,
	}
	stringMetric := config.MetricDefinition{
		MetricName: "StringMetric",
		MetricType: config.MetricDefinition_STRING,
	}
	highPrivacyFleetwideOccurrenceCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyFleetwideOccurrenceCounts",
		ReportType:           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MinValue:             minValue,
		MaxValue:             maxValue,
		EventVectorBufferMax: eventVectorBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	mediumPrivacyFleetwideOccurrenceCountsReport := config.ReportDefinition{
		ReportName:           "MediumPrivacyFleetwideOccurrenceCounts",
		ReportType:           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel:         config.ReportDefinition_MEDIUM_PRIVACY,
		MinValue:             minValue,
		MaxValue:             maxValue,
		EventVectorBufferMax: eventVectorBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	lowPrivacyFleetwideOccurrenceCountsReport := config.ReportDefinition{
		ReportName:           "LowPrivacyFleetwideOccurrenceCounts",
		ReportType:           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel:         config.ReportDefinition_LOW_PRIVACY,
		MinValue:             minValue,
		MaxValue:             maxValue,
		EventVectorBufferMax: eventVectorBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	noAddedPrivacyFleetwideOccurrenceCountsReport := config.ReportDefinition{
		ReportName:   "NoAddedPrivacyFleetwideOccurrenceCounts",
		ReportType:   config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel: config.ReportDefinition_NO_ADDED_PRIVACY,
	}
	highPrivacyStringCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyStringCounts",
		ReportType:           config.ReportDefinition_STRING_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MaxCount:             maxCount,
		EventVectorBufferMax: smallEventVectorBufferMax,
		StringBufferMax:      stringBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	noAddedPrivacyStringCountsReport := config.ReportDefinition{
		ReportName:      "NoAddedPrivacyStringCounts",
		ReportType:      config.ReportDefinition_STRING_COUNTS,
		PrivacyLevel:    config.ReportDefinition_NO_ADDED_PRIVACY,
		StringBufferMax: stringBufferMax,
	}
	unsetPrivacyLevelReport := config.ReportDefinition{
		ReportName: "UnsetPrivacyFleetwideOccurrenceCounts",
		ReportType: config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
	}

	calc, err := privacy.NewPrivacyEncodingParamsCalculatorForTesting(testParamRecords)
	if err != nil {
		t.Errorf("Failed precondition: failed to create PrivacyEncodingParamsCalculator. Error: %v", err)
	}

	type args struct {
		metric *config.MetricDefinition
		report *config.ReportDefinition
	}
	type expectedParams struct {
		usePoissonMechanismForPrivacy bool
		poissonMean                   float64
		numIndexPoints                uint32
	}
	var tests = []struct {
		input    args
		expected expectedParams
	}{
		// Valid inputs:
		// For each report, the sparsity is |eventCodeBufferMax| = 10 and the target
		// population is 15000.
		//
		// These reports uses the Poisson mechanism, so all parameters should be unchanged and sketch params should not be populated..
		{args{&occurrenceMetric, &highPrivacyFleetwideOccurrenceCountsReport}, expectedParams{true, 20.0, 25}},
		{args{&occurrenceMetric, &mediumPrivacyFleetwideOccurrenceCountsReport}, expectedParams{true, 20.0, 25}},
		{args{&occurrenceMetric, &lowPrivacyFleetwideOccurrenceCountsReport}, expectedParams{true, 20.0, 25}},
		{args{&stringMetric, &highPrivacyStringCountsReport}, expectedParams{true, 20.0, 25}},
		// These reports have no added privacy, so all parameters should be 0.
		{args{&occurrenceMetric, &noAddedPrivacyFleetwideOccurrenceCountsReport}, expectedParams{false, 0.0, 0}},
		{args{&stringMetric, &noAddedPrivacyStringCountsReport}, expectedParams{false, 0.0, 0}},
		// The report has no privacy level set, so both PoissonMean and NumIndexPoints should remain 0.
		// (All real reports should have a privacy level, enforced by the config validator.
		// However, we want to allow test reports with an unset privacy level.)
		{args{&occurrenceMetric, &unsetPrivacyLevelReport}, expectedParams{false, 0.0, 0}},
	}
	for _, test := range tests {
		err := populateParamsForReport(calc, test.input.metric, test.input.report)
		if err != nil {
			t.Errorf("populateParamsForReport() failed for report %s: %v", test.input.report.ReportName, err)
		} else {
			if test.input.report.UsePoissonMechanismForPrivacy != test.expected.usePoissonMechanismForPrivacy {
				t.Errorf("populateParamsForReport() wrote incorrect UsePoissonMechanismForPrivacy for report %s: expected %t, got %t",
					test.input.report.ReportName, test.expected.usePoissonMechanismForPrivacy, test.input.report.UsePoissonMechanismForPrivacy)
			}
			if test.input.report.PoissonMean != test.expected.poissonMean {
				t.Errorf("populateParamsForReport() wrote incorrect PoissonMean for report %s: expected %f, got %f",
					test.input.report.ReportName, test.expected.poissonMean, test.input.report.PoissonMean)
			}
			if test.input.report.NumIndexPoints != test.expected.numIndexPoints {
				t.Errorf("populateParamsForReport() wrote incorrect NumIndexPoints for report %s: expected %d, got %d",
					test.input.report.ReportName, test.expected.numIndexPoints, test.input.report.NumIndexPoints)
			}
		}
	}
}

// Test cases where the report's integer range size is smaller than the number of index
// points given by |testParamRecords|. In this case the integer range size should be used
// as the number of index points.
func TestPopulateParamsForSmallRangeReport(t *testing.T) {
	var eventVectorBufferMax uint64 = 5
	var smallEventVectorBufferMax uint64 = 2
	var minValue int64 = 0
	var maxValue int64 = 1
	var maxCount uint64 = 1
	var numLinearBuckets uint32 = 2
	var stringBufferMax uint32 = 1

	linearBuckets := config.LinearIntegerBuckets{NumBuckets: numLinearBuckets}
	buckets := config.IntegerBuckets{
		Buckets: &config.IntegerBuckets_Linear{&linearBuckets},
	}

	occurrenceMetric := config.MetricDefinition{
		MetricName: "OccurrenceMetric",
		MetricType: config.MetricDefinition_OCCURRENCE,
	}
	integerMetric := config.MetricDefinition{
		MetricName: "IntegerMetric",
		MetricType: config.MetricDefinition_INTEGER,
	}
	stringMetric := config.MetricDefinition{
		MetricName: "StringMetric",
		MetricType: config.MetricDefinition_STRING,
	}

	highPrivacyFleetwideOccurrenceCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyFleetwideOccurrenceCounts",
		ReportType:           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MinValue:             minValue,
		MaxValue:             maxValue,
		EventVectorBufferMax: eventVectorBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	highPrivacyFleetwideHistogramsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyFleetwideHistograms",
		ReportType:           config.ReportDefinition_FLEETWIDE_HISTOGRAMS,
		IntBuckets:           &buckets,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MaxCount:             maxCount,
		EventVectorBufferMax: eventVectorBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	highPrivacyUniqueDeviceStringCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyUniqueDeviceStringCounts",
		ReportType:           config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		EventVectorBufferMax: smallEventVectorBufferMax,
		StringBufferMax:      stringBufferMax,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}

	calc, err := privacy.NewPrivacyEncodingParamsCalculatorForTesting(testParamRecords)
	if err != nil {
		t.Errorf("Failed precondition: failed to create PrivacyEncodingParamsCalculator. Error: %v", err)
	}

	type args struct {
		metric *config.MetricDefinition
		report *config.ReportDefinition
	}
	type expectedParams struct {
		usePoissonMechanismForPrivacy bool
		poissonMean                   float64
		numIndexPoints                uint32
	}
	var tests = []struct {
		input    args
		valid    bool
		expected expectedParams
	}{
		// Valid inputs:
		// For each report, the target population is 15000.
		//
		// These reports uses the Poisson mechanism, so all parameters should be unchanged and sketch params should not be populated..
		// The sparsity is |eventCodeBufferMax| = 5.
		{args{&occurrenceMetric, &highPrivacyFleetwideOccurrenceCountsReport}, true,
			expectedParams{true, 20.0, 25}},
		// The sparsity is |eventCodeBufferMax| * |numLinearBuckets| = 10.
		{args{&integerMetric, &highPrivacyFleetwideHistogramsReport}, true,
			expectedParams{true, 20.0, 25}},
		{args{&stringMetric, &highPrivacyUniqueDeviceStringCountsReport}, true, expectedParams{true, 20.0, 25}},
	}
	for _, test := range tests {
		err := populateParamsForReport(calc, test.input.metric, test.input.report)
		if test.valid && err != nil {
			t.Errorf("populateParamsForReport() failed for report %s: %v", test.input.report.ReportName, err)
		} else if !test.valid && err == nil {
			t.Errorf("populateParamsForReport() accepted invalid input: metric %s, report %s", test.input.metric.MetricName, test.input.report.ReportName)
		} else {
			if test.input.report.UsePoissonMechanismForPrivacy != test.expected.usePoissonMechanismForPrivacy {
				t.Errorf("populateParamsForReport() wrote incorrect UsePoissonMechanismForPrivacy for report %s: expected %t, got %t",
					test.input.report.ReportName, test.expected.usePoissonMechanismForPrivacy, test.input.report.UsePoissonMechanismForPrivacy)
			}
			if test.input.report.PoissonMean != test.expected.poissonMean {
				t.Errorf("populateParamsForReport() wrote incorrect PoissonMean for report %s: expected %f, got %f",
					test.input.report.ReportName, test.expected.poissonMean, test.input.report.PoissonMean)
			}
			if test.input.report.NumIndexPoints != test.expected.numIndexPoints {
				t.Errorf("populateParamsForReport() wrote incorrect NumIndexPoints for report %s: expected %d, got %d",
					test.input.report.ReportName, test.expected.numIndexPoints, test.input.report.NumIndexPoints)
			}
		}
	}
}

func TestPopulateStringSketchParams(t *testing.T) {
	var smallEventVectorBufferMax uint64 = 2
	var stringBufferMax uint32 = 1
	var maxCount uint64 = 100

	stringMetric := config.MetricDefinition{
		MetricName: "StringMetric",
		MetricType: config.MetricDefinition_STRING,
	}
	highPrivacyStringCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyStringCounts",
		ReportType:           config.ReportDefinition_STRING_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MaxCount:             maxCount,
		EventVectorBufferMax: smallEventVectorBufferMax,
		StringBufferMax:      stringBufferMax,
	}
	noAddedPrivacyStringCountsReport := config.ReportDefinition{
		ReportName:      "NoAddedPrivacyStringCounts",
		ReportType:      config.ReportDefinition_STRING_COUNTS,
		PrivacyLevel:    config.ReportDefinition_NO_ADDED_PRIVACY,
		StringBufferMax: stringBufferMax,
	}
	highPrivacyUniqueDeviceStringCountsReport := config.ReportDefinition{
		ReportName:           "HighPrivacyUniqueDeviceStringCounts",
		ReportType:           config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		EventVectorBufferMax: smallEventVectorBufferMax,
		StringBufferMax:      stringBufferMax,
	}
	noAddedPrivacyUniqueDeviceStringCountsReport := config.ReportDefinition{
		ReportName:      "NoAddedPrivacyUniqueDeviceStringCounts",
		ReportType:      config.ReportDefinition_UNIQUE_DEVICE_STRING_COUNTS,
		PrivacyLevel:    config.ReportDefinition_NO_ADDED_PRIVACY,
		StringBufferMax: stringBufferMax,
	}

	calc, err := privacy.NewPrivacyEncodingParamsCalculatorForTesting(testParamRecords)
	if err != nil {
		t.Errorf("Failed precondition: failed to create PrivacyEncodingParamsCalculator. Error: %v", err)
	}

	type args struct {
		metric *config.MetricDefinition
		report *config.ReportDefinition
	}
	type expectedParams struct {
		hasSketchParams bool
		numHashes       int32
		numCellsPerHash int32
	}
	var tests = []struct {
		input    args
		expected expectedParams
	}{
		// These reports uses the Poisson mechanism, so sketch params should not be populated.
		{args{&stringMetric, &highPrivacyStringCountsReport}, expectedParams{false, 0, 0}},
		{args{&stringMetric, &highPrivacyUniqueDeviceStringCountsReport}, expectedParams{false, 0, 0}},
		// These reports have no added privacy, so sketch params should not be populated.
		{args{&stringMetric, &noAddedPrivacyStringCountsReport}, expectedParams{false, 0, 0}},
		{args{&stringMetric, &noAddedPrivacyUniqueDeviceStringCountsReport}, expectedParams{false, 0, 0}},
	}
	for _, test := range tests {
		err := populateParamsForReport(calc, test.input.metric, test.input.report)
		if err != nil {
			t.Errorf("populateParamsForReport() failed for report %s: %v", test.input.report.ReportName, err)
		} else {
			params := test.input.report.GetStringSketchParams()
			if test.expected.hasSketchParams == false {
				if params != nil {
					t.Errorf("populateParamsForReport() populated StringSketchParams when not expected for report %s", test.input.report.ReportName)
				}
			} else {
				if params.NumHashes != test.expected.numHashes {
					t.Errorf("populateParamsForReport() wrote incorrect StringSketchParams.NumHashes for report %s: expected %d, got %d",
						test.input.report.ReportName, test.expected.numHashes, params.NumHashes)
				}
				if params.NumCellsPerHash != test.expected.numCellsPerHash {
					t.Errorf("populateParamsForReport() wrote incorrect StringSketchParams.NumCellsPerHash for report %s: expected %d, got %d",
						test.input.report.ReportName, test.expected.numCellsPerHash, params.NumCellsPerHash)
				}
			}
		}
	}
}

func TestPopulateParamsForConfig(t *testing.T) {
	cobaltReport := config.ReportDefinition{
		ReportName:           "CobaltReport",
		ReportType:           config.ReportDefinition_FLEETWIDE_OCCURRENCE_COUNTS,
		PrivacyLevel:         config.ReportDefinition_HIGH_PRIVACY,
		MinValue:             0,
		MaxValue:             10,
		EventVectorBufferMax: 10,
		PoissonMean:          20,
		NumIndexPoints:       25,
	}
	cobaltMetric := config.MetricDefinition{
		MetricName: "CobaltMetric",
		MetricType: config.MetricDefinition_OCCURRENCE,
		Reports:    []*config.ReportDefinition{&cobaltReport},
	}

	c := ProjectConfigData{}
	c.ProjectConfigFile = &config.ProjectConfigFile{MetricDefinitions: []*config.MetricDefinition{&cobaltMetric}}

	calc, err := privacy.NewPrivacyEncodingParamsCalculatorForTesting(testParamRecords)
	if err != nil {
		t.Errorf("Failed precondition: failed to create PrivacyEncodingParamsCalculator. Error: %v", err)
	}

	// Expect cobaltReport to be unchanged by `populateParamsForConfig`.
	cobaltReportBefore := cobaltReport

	err = populateParamsForConfig(calc, &c)
	if err != nil {
		t.Errorf("Failed to populate params for valid config. Error: %v", err)
	}

	if cobaltReport.PrivacyLevel > config.ReportDefinition_NO_ADDED_PRIVACY && cobaltReport.UsePoissonMechanismForPrivacy != true {
		t.Errorf("Incorrect UsePoissonMechanismForPrivacy for report %s. Expected true, got false",
			cobaltReport.ReportName)
	}
	if cobaltReport.PrivacyLevel <= config.ReportDefinition_NO_ADDED_PRIVACY && cobaltReport.UsePoissonMechanismForPrivacy != false {
		t.Errorf("Incorrect UsePoissonMechanismForPrivacy for report %s. Expected false, got true",
			cobaltReport.ReportName)
	}
	if cobaltReport.PoissonMean != cobaltReportBefore.PoissonMean {
		t.Errorf("Expected that report %s would be unchanged by parameter calculation. Expected `poisson_mean` = %f, got %f",
			cobaltReport.ReportName, cobaltReportBefore.PoissonMean, cobaltReport.PoissonMean)
	}
	if cobaltReport.NumIndexPoints != cobaltReportBefore.NumIndexPoints {
		t.Errorf("Expected that report %s would be unchanged by parameter calculation. Expected `num_index_points` = %d, got %d",
			cobaltReport.ReportName, cobaltReportBefore.NumIndexPoints, cobaltReport.NumIndexPoints)
	}
	if cobaltReport.ProbBitFlip != cobaltReportBefore.ProbBitFlip {
		t.Errorf("Expected that report %s would be unchanged by parameter calculation. Expected `prob_bit_flip` = %f, got %f",
			cobaltReport.ReportName, cobaltReportBefore.ProbBitFlip, cobaltReport.ProbBitFlip)
	}
}
