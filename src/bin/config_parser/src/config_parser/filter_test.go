package config_parser

import (
	"testing"

	"config"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

var redactTests = []struct {
	before proto.Message
	after  proto.Message
}{
	{
		before: &config.MetricDefinition{
			MetricName: "A Metric!",
			MetaData: &config.MetricDefinition_Metadata{
				ExpirationDate: "A DATE!",
				Owner:          []string{"Someone"},
			},
		},
		after: &config.MetricDefinition{
			MetricName: "A Metric!",
			MetaData:   &config.MetricDefinition_Metadata{},
		},
	},

	{
		before: &config.ReportDefinition{
			ReportName:    "A Report!",
			CandidateList: []string{"Candidate1", "Candidate2", "Candidate3"},
		},
		after: &config.ReportDefinition{
			ReportName: "A Report!",
		},
	},
}

func TestRedact(t *testing.T) {
	for _, tt := range redactTests {
		if proto.Equal(tt.before, tt.after) {
			t.Errorf("%v\n==\n%v", prototext.Format(tt.before), prototext.Format(tt.after))
		}

		redact(tt.before.ProtoReflect())

		if !proto.Equal(tt.before, tt.after) {
			t.Errorf("%v\n!=\n%v", prototext.Format(tt.before), prototext.Format(tt.after))
		}
	}
}

func TestFilterCobalt10FromProjectConfig(t *testing.T) {

	project := config.ProjectConfig{
		Metrics: []*config.MetricDefinition{
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_EVENT_OCCURRED,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_EVENT_COUNT,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_ELAPSED_TIME,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_FRAME_RATE,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_MEMORY_USAGE,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_INT_HISTOGRAM,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_OCCURRENCE,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_INTEGER,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_INTEGER_HISTOGRAM,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_STRING,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_CUSTOM,
			},
		},
	}

	expected := config.ProjectConfig{
		Metrics: []*config.MetricDefinition{
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_OCCURRENCE,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_INTEGER,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_INTEGER_HISTOGRAM,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_STRING,
			},
			&config.MetricDefinition{
				MetricType: config.MetricDefinition_CUSTOM,
			},
		},
	}

	filterCobalt10FromProjectConfig(&project)

	if !proto.Equal(&project, &expected) {
		t.Errorf("%v\n!=\n%v", prototext.Format(&project), prototext.Format(&expected))
	}
}

func TestFilterCobalt10FromCustomerConfig(t *testing.T) {
	customer := config.CustomerConfig{
		Projects: []*config.ProjectConfig{
			&config.ProjectConfig{},

			&config.ProjectConfig{
				Metrics: []*config.MetricDefinition{
					&config.MetricDefinition{
						MetricType: config.MetricDefinition_EVENT_OCCURRED,
					},
					&config.MetricDefinition{
						MetricType: config.MetricDefinition_INTEGER,
					},
				},
			},

			&config.ProjectConfig{
				Metrics: []*config.MetricDefinition{
					&config.MetricDefinition{
						MetricType: config.MetricDefinition_EVENT_OCCURRED,
					},
				},
			},
		},
	}

	expected := config.CustomerConfig{
		Projects: []*config.ProjectConfig{
			&config.ProjectConfig{
				Metrics: []*config.MetricDefinition{
					&config.MetricDefinition{
						MetricType: config.MetricDefinition_INTEGER,
					},
				},
			},
		},
	}

	filterCobalt10FromCustomerConfig(&customer)

	if !proto.Equal(&customer, &expected) {
		t.Errorf("%v\n!=\n%v", prototext.Format(&customer), prototext.Format(&expected))
	}
}
