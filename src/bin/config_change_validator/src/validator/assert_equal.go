// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// maxReportedChanges caps how many changes the AssertRegistriesEqual error
// lists, so a large accidental change still gives a readable message.
const maxReportedChanges = 50

// AssertRegistriesEqual returns an error when oldRegistry and newRegistry
// differ in any field. The comparison is exact: lists must have the same
// entries in the same order. The error lists each changed customer, project,
// metric, and report, matched by ID, with the names of the fields that
// changed.
func AssertRegistriesEqual(oldRegistry, newRegistry *config.CobaltRegistry) error {
	changes := registryChanges(oldRegistry, newRegistry)
	if len(changes) == 0 {
		if proto.Equal(oldRegistry, newRegistry) {
			return nil
		}
		// A difference the walk below can't name, such as unknown fields.
		changes = []string{"registry: other differences"}
	}
	if len(changes) > maxReportedChanges {
		more := len(changes) - maxReportedChanges
		changes = append(changes[:maxReportedChanges], fmt.Sprintf("... and %d more", more))
	}
	return fmt.Errorf("the compiled registry changed, but the change asked for no change (COBALT_ASSERT_EQUAL_REGISTRY or --assert_equal). Changed:\n  %s", strings.Join(changes, "\n  "))
}

func registryChanges(oldRegistry, newRegistry *config.CobaltRegistry) []string {
	changes := fieldChanges("registry", oldRegistry, newRegistry, "customers")
	return append(changes, childChanges("", "customer", oldRegistry.GetCustomers(), newRegistry.GetCustomers(),
		func(c *config.CustomerConfig) uint32 { return c.GetCustomerId() },
		func(c *config.CustomerConfig) string { return c.GetCustomerName() },
		customerChanges)...)
}

func customerChanges(scope string, oldCust, newCust *config.CustomerConfig) []string {
	changes := fieldChanges(scope, oldCust, newCust, "projects")
	return append(changes, childChanges(scope, "project", oldCust.GetProjects(), newCust.GetProjects(),
		func(p *config.ProjectConfig) uint32 { return p.GetProjectId() },
		func(p *config.ProjectConfig) string { return p.GetProjectName() },
		projectChanges)...)
}

func projectChanges(scope string, oldProj, newProj *config.ProjectConfig) []string {
	changes := fieldChanges(scope, oldProj, newProj, "metrics")
	return append(changes, childChanges(scope, "metric", oldProj.GetMetrics(), newProj.GetMetrics(),
		func(m *config.MetricDefinition) uint32 { return m.GetId() },
		func(m *config.MetricDefinition) string { return m.GetMetricName() },
		metricChanges)...)
}

func metricChanges(scope string, oldMetric, newMetric *config.MetricDefinition) []string {
	changes := fieldChanges(scope, oldMetric, newMetric, "reports")
	return append(changes, childChanges(scope, "report", oldMetric.GetReports(), newMetric.GetReports(),
		func(r *config.ReportDefinition) uint32 { return r.GetId() },
		func(r *config.ReportDefinition) string { return r.GetReportName() },
		func(scope string, oldReport, newReport *config.ReportDefinition) []string {
			return fieldChanges(scope, oldReport, newReport, "")
		})...)
}

// childChanges matches oldChildren and newChildren by ID and lists the ones
// that were added, removed, or changed, plus a change in their order.
// Customers and projects are labeled by name ("fuchsia/local_storage");
// metrics and reports also carry their ID, since names can be reused after a
// rename.
func childChanges[T proto.Message](parentScope, kind string, oldChildren, newChildren []T, id func(T) uint32, name func(T) string, changesOf func(scope string, oldChild, newChild T) []string) []string {
	label := func(c T) string {
		switch kind {
		case "customer":
			return name(c)
		case "project":
			return parentScope + "/" + name(c)
		default:
			return fmt.Sprintf("%s %s %s (id %d)", parentScope, kind, name(c), id(c))
		}
	}

	newByID := make(map[uint32]T, len(newChildren))
	for _, c := range newChildren {
		newByID[id(c)] = c
	}
	var changes []string
	var oldOrder, newOrder []uint32
	inOld := make(map[uint32]bool, len(oldChildren))
	for _, oldChild := range oldChildren {
		inOld[id(oldChild)] = true
		newChild, ok := newByID[id(oldChild)]
		if !ok {
			changes = append(changes, label(oldChild)+": removed")
			continue
		}
		oldOrder = append(oldOrder, id(oldChild))
		changes = append(changes, changesOf(label(newChild), oldChild, newChild)...)
	}
	for _, c := range newChildren {
		if !inOld[id(c)] {
			changes = append(changes, label(c)+": added")
			continue
		}
		newOrder = append(newOrder, id(c))
	}
	if !equalIDs(oldOrder, newOrder) {
		scope := parentScope
		if scope == "" {
			scope = "registry"
		}
		changes = append(changes, fmt.Sprintf("%s: %s order changed", scope, kind))
	}
	return changes
}

func equalIDs(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// fieldChanges returns "<scope>: <field names>" when oldMsg and newMsg differ
// in any field other than skipField, or nil when they don't.
func fieldChanges(scope string, oldMsg, newMsg proto.Message, skipField protoreflect.Name) []string {
	oldRef, newRef := oldMsg.ProtoReflect(), newMsg.ProtoReflect()
	var names []string
	fields := oldRef.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if fd.Name() == skipField {
			continue
		}
		if !proto.Equal(onlyField(oldRef, fd), onlyField(newRef, fd)) {
			names = append(names, string(fd.Name()))
		}
	}
	if len(names) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%s: %s", scope, strings.Join(names, ", "))}
}

// onlyField returns a copy of m that keeps only field fd. The copy shares
// fd's value with m, so callers must not modify it.
func onlyField(m protoreflect.Message, fd protoreflect.FieldDescriptor) proto.Message {
	out := m.New()
	if m.Has(fd) {
		out.Set(fd, m.Get(fd))
	}
	return out.Interface()
}
