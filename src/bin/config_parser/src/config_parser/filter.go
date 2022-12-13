package config_parser

import (
	"config"
	"fmt"
	"strconv"
	"strings"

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
		if Cobalt11MetricTypesSet[m.MetricType] {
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

// parseCustomerAndProject parses a customer ID and project ID from a project string.
func parseCustomerAndProject(project string) (uint32, uint32, error) {
	projectStrings := strings.Split(project, ":")
	if len(projectStrings) > 2 {
		return 0, 0, fmt.Errorf("project string must be in the form 'customer_id:project_id': %v", project)
	}
	if len(projectStrings) < 2 {
		return 0, 0, fmt.Errorf("project string must be in the form 'customer_id:project_id': %v", project)
	}
	customerId, err := strconv.ParseUint(projectStrings[0], 10, 32)
	if err != nil {
		return 0, 0, err
	}
	projectId, err := strconv.ParseUint(projectStrings[1], 10, 32)
	if err != nil {
		return 0, 0, err
	}
	return uint32(customerId), uint32(projectId), nil
}

// RemoveExcludedProjects removes filtered projects from the configs.
func RemoveExcludedProjects(excludeProjects []string, configs []ProjectConfigData) ([]ProjectConfigData, error) {
	// Build a map of customer IDs to a set of the project IDs to filter.
	customersToFilter := make(map[uint32]map[uint32]bool)
	for _, excludeProject := range excludeProjects {
		customerId, projectId, err := parseCustomerAndProject(excludeProject)
		if err != nil {
			return nil, err
		}
		customer, ok := customersToFilter[customerId]
		if !ok {
			customersToFilter[customerId] = make(map[uint32]bool)
			customer = customersToFilter[customerId]
		}
		customer[projectId] = true
	}
	filteredConfigs := configs[:0]
	for _, config := range configs {
		if customer, ok := customersToFilter[config.CustomerId]; ok {
			if _, ok = customer[config.ProjectId]; ok {
				continue
			}
		}
		filteredConfigs = append(filteredConfigs, config)
	}
	return filteredConfigs, nil
}

// RemoveProjectsNotIncluded filters customers/projects in the configs.
func RemoveProjectsNotIncluded(includeCustomers []string, includeProjects []string, configs []ProjectConfigData) ([]ProjectConfigData, error) {
	// Build a map of customer IDs to include.
	customersToInclude := make(map[uint32]bool)
	for _, includeCustomer := range includeCustomers {
		customerId, err := strconv.ParseUint(includeCustomer, 10, 32)
		if err != nil {
			return nil, err
		}
		customersToInclude[uint32(customerId)] = true
	}
	// Build a map of customer IDs to a set of the project IDs to include.
	customersWithProjectsToInclude := make(map[uint32]map[uint32]bool)
	for _, includeProject := range includeProjects {
		customerId, projectId, err := parseCustomerAndProject(includeProject)
		if err != nil {
			return nil, err
		}
		customer, ok := customersWithProjectsToInclude[customerId]
		if !ok {
			customersWithProjectsToInclude[customerId] = make(map[uint32]bool)
			customer = customersWithProjectsToInclude[customerId]
		}
		customer[projectId] = true
	}
	includedConfigs := configs[:0]
	for _, config := range configs {
		if _, ok := customersToInclude[config.CustomerId]; ok {
			includedConfigs = append(includedConfigs, config)
		} else if customer, ok := customersWithProjectsToInclude[config.CustomerId]; ok {
			if _, ok = customer[config.ProjectId]; ok {
				includedConfigs = append(includedConfigs, config)
			}
		}
	}
	return includedConfigs, nil
}
