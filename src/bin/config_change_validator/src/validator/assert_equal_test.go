// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
)

func assertEqualTestRegistry() *config.CobaltRegistry {
	return &config.CobaltRegistry{
		Customers: []*config.CustomerConfig{{
			CustomerId:   1,
			CustomerName: "fuchsia",
			Projects: []*config.ProjectConfig{
				{
					ProjectId:   10,
					ProjectName: "local_storage",
					Metrics: []*config.MetricDefinition{{
						Id:         1,
						MetricName: "storage_usage",
						Reports: []*config.ReportDefinition{
							{
								Id:         1,
								ReportName: "daily_device_counts",
							},
							{
								Id:         2,
								ReportName: "weekly_device_counts",
							},
						},
					}},
				},
				{
					ProjectId:   11,
					ProjectName: "wlan",
				},
			},
		}},
	}
}

const assertEqualMetric = "fuchsia/local_storage metric storage_usage (id 1)"

func TestAssertRegistriesEqual(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(r *config.CobaltRegistry)
		// wantChanges is empty when the registries should compare equal.
		wantChanges []string
	}{
		{
			name:   "equal",
			mutate: func(r *config.CobaltRegistry) {},
		},
		{
			name: "report_fields_changed",
			mutate: func(r *config.CobaltRegistry) {
				rep := r.Customers[0].Projects[0].Metrics[0].Reports[0]
				rep.LocalAggregationPeriod = config.WindowSize_WINDOW_7_DAYS
				rep.SystemProfileField = []config.SystemProfileField{config.SystemProfileField_BOARD_NAME}
			},
			wantChanges: []string{assertEqualMetric + " report daily_device_counts (id 1): local_aggregation_period, system_profile_field"},
		},
		{
			name: "metric_field_changed",
			mutate: func(r *config.CobaltRegistry) {
				r.Customers[0].Projects[0].Metrics[0].MetaData = &config.MetricDefinition_Metadata{ExpirationDate: "2027/01/01"}
			},
			wantChanges: []string{assertEqualMetric + ": meta_data"},
		},
		{
			name: "report_removed_and_metric_added",
			mutate: func(r *config.CobaltRegistry) {
				m := r.Customers[0].Projects[0].Metrics[0]
				m.Reports = m.Reports[:1]
				r.Customers[0].Projects[0].Metrics = append(r.Customers[0].Projects[0].Metrics, &config.MetricDefinition{Id: 2, MetricName: "new_metric"})
			},
			wantChanges: []string{
				assertEqualMetric + " report weekly_device_counts (id 2): removed",
				"fuchsia/local_storage metric new_metric (id 2): added",
			},
		},
		{
			name: "report_order_changed",
			mutate: func(r *config.CobaltRegistry) {
				reps := r.Customers[0].Projects[0].Metrics[0].Reports
				reps[0], reps[1] = reps[1], reps[0]
			},
			wantChanges: []string{assertEqualMetric + ": report order changed"},
		},
		{
			name: "project_added_and_removed",
			mutate: func(r *config.CobaltRegistry) {
				r.Customers[0].Projects[1] = &config.ProjectConfig{ProjectId: 12, ProjectName: "new_proj"}
			},
			wantChanges: []string{"fuchsia/wlan: removed", "fuchsia/new_proj: added"},
		},
		{
			name: "registry_and_customer_fields_changed",
			mutate: func(r *config.CobaltRegistry) {
				r.Customers[0].DeletedProjectIds = []uint32{9}
				r.DeletedCustomerIds = []uint32{2}
				r.Customers = append(r.Customers, &config.CustomerConfig{CustomerId: 3, CustomerName: "other"})
			},
			wantChanges: []string{"registry: deleted_customer_ids", "fuchsia: deleted_project_ids", "other: added"},
		},
		{
			name: "difference_outside_known_fields",
			mutate: func(r *config.CobaltRegistry) {
				// Field 1000 with varint value 1, which CobaltRegistry doesn't define.
				r.ProtoReflect().SetUnknown([]byte{0xc0, 0x3e, 0x01})
			},
			wantChanges: []string{"registry: other differences"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldReg := assertEqualTestRegistry()
			newReg := proto.Clone(oldReg).(*config.CobaltRegistry)
			tt.mutate(newReg)
			err := AssertRegistriesEqual(oldReg, newReg)
			if len(tt.wantChanges) == 0 {
				if err != nil {
					t.Fatalf("AssertRegistriesEqual() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("AssertRegistriesEqual() = nil, want changes %q", tt.wantChanges)
			}
			if got, want := changesInError(err), strings.Join(tt.wantChanges, "\n"); got != want {
				t.Errorf("AssertRegistriesEqual() listed changes:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestAssertRegistriesEqualCapsListedChanges(t *testing.T) {
	oldReg := assertEqualTestRegistry()
	newReg := proto.Clone(oldReg).(*config.CobaltRegistry)
	project := newReg.Customers[0].Projects[0]
	for i := 0; i < maxReportedChanges+5; i++ {
		project.Metrics = append(project.Metrics, &config.MetricDefinition{Id: uint32(100 + i), MetricName: fmt.Sprintf("m%d", i)})
	}
	err := AssertRegistriesEqual(oldReg, newReg)
	if err == nil {
		t.Fatal("AssertRegistriesEqual() = nil, want an error")
	}
	lines := strings.Split(changesInError(err), "\n")
	if len(lines) != maxReportedChanges+1 {
		t.Errorf("AssertRegistriesEqual() listed %d lines, want %d", len(lines), maxReportedChanges+1)
	}
	if got, want := lines[len(lines)-1], "... and 5 more"; got != want {
		t.Errorf("AssertRegistriesEqual() last line = %q, want %q", got, want)
	}
}

// changesInError returns the changes listed in an AssertRegistriesEqual
// error, one per line.
func changesInError(err error) string {
	_, list, _ := strings.Cut(err.Error(), "Changed:\n  ")
	return strings.ReplaceAll(list, "\n  ", "\n")
}
