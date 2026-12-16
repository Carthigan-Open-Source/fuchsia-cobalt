// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"strings"
	"testing"
)

func TestDeletedProjectIds(t *testing.T) {
	oldCfg := &config.CustomerConfig{
		Projects: []*config.ProjectConfig{
			{
				ProjectId: 123,
			},
		},
	}
	newCfg := &config.CustomerConfig{}

	err := CompareCustomers(oldCfg, newCfg, false)
	if err == nil {
		t.Errorf("expected invalid change, but was accepted")
	}

	if err = CompareCustomers(oldCfg, newCfg, true); err != nil {
		t.Errorf("rejected change when ignoreCompatChecks=true, got %v", err)
	}

	newCfg.DeletedProjectIds = append(newCfg.DeletedProjectIds, 123)
	if err = CompareCustomers(oldCfg, newCfg, false); err != nil {
		t.Errorf("rejected change when deleted project ID was properly recorded, got %v", err)
	}
}

func TestCompareCustomersIDMatching(t *testing.T) {
	oldWithMetric := &config.CustomerConfig{
		Projects: []*config.ProjectConfig{{
			ProjectId:   10,
			ProjectName: "ProjectA",
			Metrics: []*config.MetricDefinition{{
				Id:         1,
				MetricName: "MetricA",
				MetaData: &config.MetricDefinition_Metadata{
					MaxReleaseStage: config.ReleaseStage_GA,
				},
			}},
		}},
	}

	tests := []struct {
		name               string
		oldCfg             *config.CustomerConfig
		newCfg             *config.CustomerConfig
		ignoreCompatChecks bool
		wantErrSubstring   string
	}{
		{
			name:   "RejectsIncompatibleChangeInRenamedProject",
			oldCfg: oldWithMetric,
			newCfg: &config.CustomerConfig{
				Projects: []*config.ProjectConfig{{
					ProjectId:   10,
					ProjectName: "ProjectB",
				}},
			},
			ignoreCompatChecks: false,
			wantErrSubstring:   "for project 'ProjectA' (ID 10): for metric 'MetricA' (ID 1): the deleted metric's ID must be added to the deleted_metrics",
		},
		{
			name:   "AcceptsReusingDeletedProjectNameWithNewProjectId",
			oldCfg: oldWithMetric,
			newCfg: &config.CustomerConfig{
				Projects: []*config.ProjectConfig{{
					ProjectId:   11,
					ProjectName: "ProjectA",
				}},
				DeletedProjectIds: []uint32{10},
			},
			ignoreCompatChecks: false,
			wantErrSubstring:   "",
		},
		{
			name: "RejectsRemovingPreviouslyDeletedProjectId",
			oldCfg: &config.CustomerConfig{
				DeletedProjectIds: []uint32{10, 20},
			},
			newCfg: &config.CustomerConfig{
				DeletedProjectIds: []uint32{10},
			},
			ignoreCompatChecks: false,
			wantErrSubstring:   "previously deleted project ID 20 is missing from deleted_project_ids",
		},
		{
			name: "AllowsRemovingPreviouslyDeletedProjectIdWhenCompatIgnored",
			oldCfg: &config.CustomerConfig{
				DeletedProjectIds: []uint32{10, 20},
			},
			newCfg: &config.CustomerConfig{
				DeletedProjectIds: []uint32{10},
			},
			ignoreCompatChecks: true,
			wantErrSubstring:   "",
		},
		{
			name:   "RejectsAlsoLogLocallyInNewProjectEvenWhenCompatIgnored",
			oldCfg: oldWithMetric,
			newCfg: &config.CustomerConfig{
				Projects: []*config.ProjectConfig{
					oldWithMetric.Projects[0],
					{
						ProjectId:   99,
						ProjectName: "NewProj",
						Metrics: []*config.MetricDefinition{{
							Id:         1,
							MetricName: "LocalMetric",
							MetaData: &config.MetricDefinition_Metadata{
								MaxReleaseStage: config.ReleaseStage_GA,
								AlsoLogLocally:  true,
							},
						}},
					},
				},
			},
			ignoreCompatChecks: true,
			wantErrSubstring:   "for project 'NewProj' (ID 99): The parameter also_log_locally",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CompareCustomers(tt.oldCfg, tt.newCfg, tt.ignoreCompatChecks)
			if tt.wantErrSubstring == "" && err != nil {
				t.Errorf("CompareCustomers() returned unexpected error: %v", err)
			}
			if tt.wantErrSubstring != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErrSubstring)) {
				t.Errorf("CompareCustomers() error = %v, want substring %q", err, tt.wantErrSubstring)
			}
		})
	}
}
