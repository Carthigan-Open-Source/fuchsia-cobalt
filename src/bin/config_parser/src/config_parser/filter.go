package config_parser

import (
	"config"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// FilterHideOnClient recursively traverses the argument and unsets the values
// of fields which are annotated with `(cobalt_options).hide_on_client = true`.
func FilterHideOnClient(c *config.CobaltRegistry) {
	redact(c.ProtoReflect())
}

// Adapted from https://blog.golang.org/protobuf-apiv2.
func redact(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if options, ok := fd.Options().(*descriptorpb.FieldOptions); ok {
			if options, ok := proto.GetExtension(options, config.E_CobaltOptions).(*config.CobaltOptions); ok {
				if options != nil && options.HideOnClient {
					m.Clear(fd)
				}
			}
		}

		switch fd.Kind() {
		case protoreflect.MessageKind, protoreflect.GroupKind:
			if !fd.IsList() && !fd.IsMap() {
				redact(v.Message())
			}
		}

		return true
	})
}

func filterCobalt10FromProjectConfig(p *config.ProjectConfig) {
	metrics := []*config.MetricDefinition{}

	for _, m := range p.Metrics {
		if Cobalt11MetricTypesSet[m.MetricType] || m.MetricType == config.MetricDefinition_CUSTOM {
			metrics = append(metrics, m)
		}
	}

	p.Metrics = metrics
}

func filterCobalt10FromCustomerConfig(c *config.CustomerConfig) {
	projects := []*config.ProjectConfig{}

	for _, p := range c.Projects {
		filterCobalt10FromProjectConfig(p)
		if len(p.Metrics) > 0 {
			projects = append(projects, p)
		}
	}

	c.Projects = projects
}

func FilterCobalt10FromCobaltRegistry(r *config.CobaltRegistry) {
	customers := []*config.CustomerConfig{}

	for _, c := range r.Customers {
		filterCobalt10FromCustomerConfig(c)
		if len(c.Projects) > 0 {
			customers = append(customers, c)
		}
	}

	r.Customers = customers
}
