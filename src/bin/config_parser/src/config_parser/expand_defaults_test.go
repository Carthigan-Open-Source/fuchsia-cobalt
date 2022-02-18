package config_parser

import (
	"config"
	"testing"
)

func TestExpandEventVectorBufferMax(t *testing.T) {
	rep := config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_SELECT_FIRST,
		EventVectorBufferMax:      0,
	}
	expandDefaultsForCobalt11Report(&rep)
	if rep.EventVectorBufferMax != 1 {
		t.Errorf("Failed to set EventVectorBufferMax to default")
	}

	rep = config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_SELECT_FIRST,
		EventVectorBufferMax:      100,
	}
	expandDefaultsForCobalt11Report(&rep)
	if rep.EventVectorBufferMax != 100 {
		t.Errorf("Overrode EventVectorBufferMax from the value set in the registry")
	}

	rep = config.ReportDefinition{
		LocalAggregationProcedure: config.ReportDefinition_AT_LEAST_ONCE,
		EventVectorBufferMax:      0,
	}
	expandDefaultsForCobalt11Report(&rep)
	if rep.EventVectorBufferMax == 1 {
		t.Errorf("Expanded EventVectorBufferMax default for non SELECT_FIRST procedure")
	}
}
