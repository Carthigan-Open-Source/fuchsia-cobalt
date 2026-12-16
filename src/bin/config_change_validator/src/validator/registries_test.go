// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"strings"
	"testing"
)

func TestCompareRegistries(t *testing.T) {
	oldWithEventCode := &config.CobaltRegistry{
		Customers: []*config.CustomerConfig{{
			CustomerId:   10,
			CustomerName: "CustomerA",
			Projects: []*config.ProjectConfig{{
				ProjectId:   100,
				ProjectName: "ProjA",
				Metrics: []*config.MetricDefinition{{
					Id:         1,
					MetricName: "MetricA",
					MetaData: &config.MetricDefinition_Metadata{
						MaxReleaseStage: config.ReleaseStage_GA,
					},
					MetricDimensions: []*config.MetricDefinition_MetricDimension{{
						EventCodes: map[uint32]string{0: "EventA"},
					}},
				}},
			}},
		}},
	}
	renamedWithoutEventCode := &config.CobaltRegistry{
		Customers: []*config.CustomerConfig{{
			CustomerId:   10,
			CustomerName: "CustomerB",
			Projects: []*config.ProjectConfig{{
				ProjectId:   100,
				ProjectName: "ProjA",
				Metrics: []*config.MetricDefinition{{
					Id:         1,
					MetricName: "MetricA",
					MetaData: &config.MetricDefinition_Metadata{
						MaxReleaseStage: config.ReleaseStage_GA,
					},
					MetricDimensions: []*config.MetricDefinition_MetricDimension{{
						EventCodes: map[uint32]string{},
					}},
				}},
			}},
		}},
	}

	tests := []struct {
		name               string
		oldRegistry        *config.CobaltRegistry
		newRegistry        *config.CobaltRegistry
		ignoreCompatChecks bool
		wantErrSubstring   string
	}{
		{
			name:               "RejectsIncompatibleChangeInRenamedCustomer",
			oldRegistry:        oldWithEventCode,
			newRegistry:        renamedWithoutEventCode,
			ignoreCompatChecks: false,
			wantErrSubstring:   "for customer 'CustomerA' (ID 10): for project 'ProjA' (ID 100): for metric 'MetricA' (ID 1): for dimension index '0': removing an event code is not allowed",
		},
		{
			name:               "AllowsIncompatibleChangeInRenamedCustomerWhenCompatIgnored",
			oldRegistry:        oldWithEventCode,
			newRegistry:        renamedWithoutEventCode,
			ignoreCompatChecks: true,
			wantErrSubstring:   "",
		},
		{
			name:        "AcceptsReusingDeletedCustomerNameWithNewCustomerId",
			oldRegistry: oldWithEventCode,
			newRegistry: &config.CobaltRegistry{
				Customers: []*config.CustomerConfig{{
					CustomerId:   11,
					CustomerName: "CustomerA",
				}},
				DeletedCustomerIds: []uint32{10},
			},
			ignoreCompatChecks: false,
			wantErrSubstring:   "",
		},
		{
			name:               "RejectsDeletedCustomerWithoutRecordingId",
			oldRegistry:        oldWithEventCode,
			newRegistry:        &config.CobaltRegistry{},
			ignoreCompatChecks: false,
			wantErrSubstring:   "for customer 'CustomerA' (ID 10): the deleted customer's ID must be added to the deleted_customer_ids",
		},
		{
			name:               "AllowsDeletedCustomerWithoutRecordingIdWhenCompatIgnored",
			oldRegistry:        oldWithEventCode,
			newRegistry:        &config.CobaltRegistry{},
			ignoreCompatChecks: true,
			wantErrSubstring:   "",
		},
		{
			name: "RejectsRemovingPreviouslyDeletedCustomerId",
			oldRegistry: &config.CobaltRegistry{
				DeletedCustomerIds: []uint32{10, 20},
			},
			newRegistry: &config.CobaltRegistry{
				DeletedCustomerIds: []uint32{10},
			},
			ignoreCompatChecks: false,
			wantErrSubstring:   "previously deleted customer ID 20 is missing from deleted_customer_ids",
		},
		{
			name: "AllowsRemovingPreviouslyDeletedCustomerIdWhenCompatIgnored",
			oldRegistry: &config.CobaltRegistry{
				DeletedCustomerIds: []uint32{10, 20},
			},
			newRegistry: &config.CobaltRegistry{
				DeletedCustomerIds: []uint32{10},
			},
			ignoreCompatChecks: true,
			wantErrSubstring:   "",
		},
		{
			name:        "RejectsAlsoLogLocallyInNewCustomerEvenWhenCompatIgnored",
			oldRegistry: &config.CobaltRegistry{},
			newRegistry: &config.CobaltRegistry{
				Customers: []*config.CustomerConfig{{
					CustomerId:   99,
					CustomerName: "NewCust",
					Projects: []*config.ProjectConfig{{
						ProjectId:   999,
						ProjectName: "NewProj",
						Metrics: []*config.MetricDefinition{{
							Id:         1,
							MetricName: "LocalMetric",
							MetaData: &config.MetricDefinition_Metadata{
								MaxReleaseStage: config.ReleaseStage_GA,
								AlsoLogLocally:  true,
							},
						}},
					}},
				}},
			},
			ignoreCompatChecks: true,
			wantErrSubstring:   "for customer 'NewCust' (ID 99): for project 'NewProj' (ID 999): The parameter also_log_locally",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CompareRegistries(tt.oldRegistry, tt.newRegistry, tt.ignoreCompatChecks)
			if tt.wantErrSubstring == "" && err != nil {
				t.Errorf("CompareRegistries() returned unexpected error: %v", err)
			}
			if tt.wantErrSubstring != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErrSubstring)) {
				t.Errorf("CompareRegistries() error = %v, want substring %q", err, tt.wantErrSubstring)
			}
		})
	}
}
