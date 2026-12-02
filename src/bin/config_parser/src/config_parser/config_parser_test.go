// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_parser

import (
	"config"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
)

func writeTestConfigDir(t *testing.T, projectsYAML string, projectMetrics map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "projects.yaml"), []byte(projectsYAML), 0o600); err != nil {
		t.Fatalf("os.WriteFile(projects.yaml) failed: %v", err)
	}
	for projPath, metricsYAML := range projectMetrics {
		fullPath := filepath.Join(dir, projPath, "metrics.yaml")
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q) failed: %v", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, []byte(metricsYAML), 0o600); err != nil {
			t.Fatalf("os.WriteFile(%q) failed: %v", fullPath, err)
		}
	}
	return dir
}

func setTestFlags(t *testing.T, dirs []string, custID, projID int64) {
	t.Helper()
	origDirs := append([]string(nil), configDirs...)
	origCustID := *customerId
	origProjID := *projectId
	t.Cleanup(func() {
		configDirs = origDirs
		*customerId = origCustID
		*projectId = origProjID
	})
	configDirs = append([]string(nil), dirs...)
	*customerId = custID
	*projectId = projID
}

func TestFlagList(t *testing.T) {
	var f flagList
	if got, want := f.String(), "[]"; got != want {
		t.Errorf("flagList.String() = %q, want %q", got, want)
	}
	if err := f.Set("dir_a"); err != nil {
		t.Fatalf("flagList.Set(%q) failed: %v", "dir_a", err)
	}
	if err := f.Set("dir_b"); err != nil {
		t.Fatalf("flagList.Set(%q) failed: %v", "dir_b", err)
	}
	wantSlice := flagList{"dir_a", "dir_b"}
	if diff := cmp.Diff(wantSlice, f); diff != "" {
		t.Errorf("flagList after Set calls diff (-want +got):\n%s", diff)
	}
	if got, want := f.String(), `["dir_a" "dir_b"]`; got != want {
		t.Errorf("flagList.String() = %q, want %q", got, want)
	}
}

func TestCheckConfigDirs(t *testing.T) {
	tests := []struct {
		name    string
		dirs    []string
		wantErr bool
	}{
		{
			name:    "nil_dirs",
			wantErr: true,
		},
		{
			name:    "empty_dirs",
			dirs:    []string{},
			wantErr: true,
		},
		{
			name: "single_dir",
			dirs: []string{"dir1"},
		},
		{
			name: "multiple_dirs",
			dirs: []string{"dir1", "dir2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkConfigDirs(tc.dirs)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkConfigDirs(%v) err = %v, wantErr = %v", tc.dirs, err, tc.wantErr)
			}
		})
	}
}

func TestAppendNewCustomers(t *testing.T) {
	tests := []struct {
		name              string
		existingCustomers map[uint32]string
		configs           []ProjectConfigData
		newConfigs        []ProjectConfigData
		wantCustomers     map[uint32]string
		wantConfigs       []ProjectConfigData
		wantErr           bool
	}{
		{
			name:       "nil_map_and_configs",
			newConfigs: []ProjectConfigData{{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"}},
			wantCustomers: map[uint32]string{
				1: "alpha",
			},
			wantConfigs: []ProjectConfigData{{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"}},
		},
		{
			name:              "multiple_projects_same_customer_in_one_call",
			existingCustomers: map[uint32]string{},
			newConfigs: []ProjectConfigData{
				{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"},
				{CustomerId: 1, CustomerName: "alpha", ProjectId: 2, ProjectName: "p2"},
			},
			wantCustomers: map[uint32]string{1: "alpha"},
			wantConfigs: []ProjectConfigData{
				{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"},
				{CustomerId: 1, CustomerName: "alpha", ProjectId: 2, ProjectName: "p2"},
			},
		},
		{
			name:              "append_distinct_customer",
			existingCustomers: map[uint32]string{1: "alpha"},
			configs:           []ProjectConfigData{{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"}},
			newConfigs:        []ProjectConfigData{{CustomerId: 2, CustomerName: "beta", ProjectId: 1, ProjectName: "p2"}},
			wantCustomers:     map[uint32]string{1: "alpha", 2: "beta"},
			wantConfigs: []ProjectConfigData{
				{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"},
				{CustomerId: 2, CustomerName: "beta", ProjectId: 1, ProjectName: "p2"},
			},
		},
		{
			name:              "duplicate_customer_id",
			existingCustomers: map[uint32]string{1: "alpha"},
			configs:           []ProjectConfigData{{CustomerId: 1, CustomerName: "alpha", ProjectId: 1, ProjectName: "p1"}},
			newConfigs: []ProjectConfigData{
				{CustomerId: 2, CustomerName: "beta", ProjectId: 1, ProjectName: "p2"},
				{CustomerId: 1, CustomerName: "alpha_dup", ProjectId: 1, ProjectName: "p3"},
			},
			wantCustomers: map[uint32]string{1: "alpha"},
			wantErr:       true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotCustomers, gotConfigs, err := appendNewCustomers(tc.existingCustomers, tc.configs, tc.newConfigs...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("appendNewCustomers(%q) err = %v, wantErr = %v", tc.name, err, tc.wantErr)
			}
			if tc.wantErr {
				if diff := cmp.Diff(tc.wantCustomers, tc.existingCustomers); diff != "" {
					t.Errorf("appendNewCustomers(%q) mutated existingCustomers on error (-want +got):\n%s", tc.name, diff)
				}
				return
			}
			if diff := cmp.Diff(tc.wantCustomers, gotCustomers); diff != "" {
				t.Errorf("appendNewCustomers(%q) customers diff (-want +got):\n%s", tc.name, diff)
			}
			if diff := cmp.Diff(tc.wantConfigs, gotConfigs, cmp.Comparer(proto.Equal)); diff != "" {
				t.Errorf("appendNewCustomers(%q) configs diff (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

func TestParseProjectConfigDataFromDirs(t *testing.T) {
	const dir1Projects = `
customers:
- customer_name: alpha
  customer_id: 1
  projects:
  - project_name: proj_one
    project_id: 10
    project_contact: alpha@example.com
  - project_name: proj_two
    project_id: 20
    project_contact: alpha@example.com
`
	const dir2Projects = `
customers:
- customer_name: beta
  customer_id: 2
  projects:
  - project_name: proj_beta
    project_id: 30
    project_contact: beta@example.com
`
	const metricsOne = `
metric_definitions:
- id: 1
  metric_name: "MetricOne"
`
	const metricsTwo = `
metric_definitions:
- id: 2
  metric_name: "MetricTwo"
`
	const metricsBeta = `
metric_definitions:
- id: 3
  metric_name: "MetricBeta"
`

	dir1 := writeTestConfigDir(t, dir1Projects, map[string]string{
		"alpha/proj_one": metricsOne,
		"alpha/proj_two": metricsTwo,
	})
	dir2 := writeTestConfigDir(t, dir2Projects, map[string]string{
		"beta/proj_beta": metricsBeta,
	})
	dupDir := writeTestConfigDir(t, dir1Projects, map[string]string{
		"alpha/proj_one": metricsOne,
		"alpha/proj_two": metricsTwo,
	})
	missingDir := filepath.Join(t.TempDir(), "does_not_exist")

	wantAlphaProjOne := ProjectConfigData{
		CustomerName:                  "alpha",
		CustomerId:                    1,
		ProjectName:                   "proj_one",
		ProjectId:                     10,
		Contact:                       "alpha@example.com",
		CustomerExperimentsNamespaces: []interface{}{},
		ProjectExperimentsNamespaces:  []interface{}{},
		ProjectConfigFile: &config.ProjectConfigFile{
			MetricDefinitions: []*config.MetricDefinition{{
				CustomerId: 1,
				ProjectId:  10,
				Id:         1,
				MetricName: "MetricOne",
			}},
		},
	}
	wantAlphaProjTwo := ProjectConfigData{
		CustomerName:                  "alpha",
		CustomerId:                    1,
		ProjectName:                   "proj_two",
		ProjectId:                     20,
		Contact:                       "alpha@example.com",
		CustomerExperimentsNamespaces: []interface{}{},
		ProjectExperimentsNamespaces:  []interface{}{},
		ProjectConfigFile: &config.ProjectConfigFile{
			MetricDefinitions: []*config.MetricDefinition{{
				CustomerId: 1,
				ProjectId:  20,
				Id:         2,
				MetricName: "MetricTwo",
			}},
		},
	}
	wantBetaProj := ProjectConfigData{
		CustomerName:                  "beta",
		CustomerId:                    2,
		ProjectName:                   "proj_beta",
		ProjectId:                     30,
		Contact:                       "beta@example.com",
		CustomerExperimentsNamespaces: []interface{}{},
		ProjectExperimentsNamespaces:  []interface{}{},
		ProjectConfigFile: &config.ProjectConfigFile{
			MetricDefinitions: []*config.MetricDefinition{{
				CustomerId: 2,
				ProjectId:  30,
				Id:         3,
				MetricName: "MetricBeta",
			}},
		},
	}

	tests := []struct {
		name       string
		dirs       []string
		customerID int64
		projectID  int64
		want       []ProjectConfigData
		wantErr    bool
	}{
		{
			name:       "empty_dirs",
			customerID: -1,
			projectID:  -1,
			wantErr:    true,
		},
		{
			name:       "all_projects_single_dir",
			dirs:       []string{dir1},
			customerID: -1,
			projectID:  -1,
			want:       []ProjectConfigData{wantAlphaProjOne, wantAlphaProjTwo},
		},
		{
			name:       "all_projects_multiple_dirs",
			dirs:       []string{dir1, dir2},
			customerID: -1,
			projectID:  -1,
			want:       []ProjectConfigData{wantAlphaProjOne, wantAlphaProjTwo, wantBetaProj},
		},
		{
			name:       "all_projects_negative_project_id",
			dirs:       []string{dir1, dir2},
			customerID: 2,
			projectID:  -1,
			want:       []ProjectConfigData{wantAlphaProjOne, wantAlphaProjTwo, wantBetaProj},
		},
		{
			name:       "all_projects_negative_customer_id",
			dirs:       []string{dir1, dir2},
			customerID: -1,
			projectID:  30,
			want:       []ProjectConfigData{wantAlphaProjOne, wantAlphaProjTwo, wantBetaProj},
		},
		{
			name:       "all_projects_duplicate_customer",
			dirs:       []string{dir1, dupDir},
			customerID: -1,
			projectID:  -1,
			wantErr:    true,
		},
		{
			name:       "all_projects_missing_dir",
			dirs:       []string{dir1, missingDir},
			customerID: -1,
			projectID:  -1,
			wantErr:    true,
		},
		{
			name:       "single_project_found_in_first_dir",
			dirs:       []string{dir1, dir2},
			customerID: 1,
			projectID:  20,
			want:       []ProjectConfigData{wantAlphaProjTwo},
		},
		{
			name:       "single_project_found_in_second_dir",
			dirs:       []string{dir1, dir2},
			customerID: 2,
			projectID:  30,
			want:       []ProjectConfigData{wantBetaProj},
		},
		{
			name:       "single_project_not_found",
			dirs:       []string{dir1, dir2},
			customerID: 99,
			projectID:  99,
			wantErr:    true,
		},
		{
			name:       "single_project_duplicate_customer",
			dirs:       []string{dir1, dupDir},
			customerID: 1,
			projectID:  10,
			wantErr:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseProjectConfigDataFromDirs(tc.dirs, tc.customerID, tc.projectID)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseProjectConfigDataFromDirs(%v, %d, %d) err = %v, wantErr = %v", tc.dirs, tc.customerID, tc.projectID, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if diff := cmp.Diff(tc.want, got, cmp.Comparer(proto.Equal)); diff != "" {
				t.Errorf("parseProjectConfigDataFromDirs(%v, %d, %d) diff (-want +got):\n%s", tc.dirs, tc.customerID, tc.projectID, diff)
			}
		})
	}
}

func TestConfigFilesFromDirs(t *testing.T) {
	const dir1Projects = `
customers:
- customer_name: alpha
  customer_id: 1
  projects:
  - project_name: proj_one
    project_id: 10
    project_contact: alpha@example.com
  - project_name: proj_two
    project_id: 20
    project_contact: alpha@example.com
`
	const dir2Projects = `
customers:
- customer_name: beta
  customer_id: 2
  projects:
  - project_name: proj_beta
    project_id: 30
    project_contact: beta@example.com
`

	dir1 := writeTestConfigDir(t, dir1Projects, nil)
	dir2 := writeTestConfigDir(t, dir2Projects, nil)
	missingDir := filepath.Join(t.TempDir(), "does_not_exist")

	tests := []struct {
		name    string
		dirs    []string
		want    []string
		wantErr bool
	}{
		{
			name:    "empty_dirs",
			wantErr: true,
		},
		{
			name: "single_dir",
			dirs: []string{dir1},
			want: []string{
				filepath.Join(dir1, "projects.yaml"),
				filepath.Join(dir1, "alpha", "proj_one", "metrics.yaml"),
				filepath.Join(dir1, "alpha", "proj_two", "metrics.yaml"),
			},
		},
		{
			name: "multiple_dirs",
			dirs: []string{dir1, dir2},
			want: []string{
				filepath.Join(dir1, "projects.yaml"),
				filepath.Join(dir1, "alpha", "proj_one", "metrics.yaml"),
				filepath.Join(dir1, "alpha", "proj_two", "metrics.yaml"),
				filepath.Join(dir2, "projects.yaml"),
				filepath.Join(dir2, "beta", "proj_beta", "metrics.yaml"),
			},
		},
		{
			name:    "first_dir_missing_second_valid",
			dirs:    []string{missingDir, dir1},
			wantErr: true,
		},
		{
			name:    "first_dir_valid_second_missing",
			dirs:    []string{dir1, missingDir},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := configFilesFromDirs(tc.dirs)
			if (err != nil) != tc.wantErr {
				t.Fatalf("configFilesFromDirs(%v) err = %v, wantErr = %v", tc.dirs, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("configFilesFromDirs(%v) diff (-want +got):\n%s", tc.dirs, diff)
			}
		})
	}
}

func TestParseProjectConfigDataFromFlags(t *testing.T) {
	const projectsYAML = `
customers:
- customer_name: alpha
  customer_id: 1
  projects:
  - project_name: proj_one
    project_id: 10
    project_contact: alpha@example.com
  - project_name: proj_two
    project_id: 20
    project_contact: alpha@example.com
`
	const metricsOneYAML = `
metric_definitions:
- id: 1
  metric_name: "MetricOne"
`
	const metricsTwoYAML = `
metric_definitions:
- id: 2
  metric_name: "MetricTwo"
`
	dir := writeTestConfigDir(t, projectsYAML, map[string]string{
		"alpha/proj_one": metricsOneYAML,
		"alpha/proj_two": metricsTwoYAML,
	})

	setTestFlags(t, nil, -1, -1)
	if _, err := ParseProjectConfigDataFromFlags(); err == nil {
		t.Errorf("ParseProjectConfigDataFromFlags() with empty config_dir = nil err, want error")
	}

	setTestFlags(t, []string{dir}, 1, 10)
	got, err := ParseProjectConfigDataFromFlags()
	if err != nil {
		t.Fatalf("ParseProjectConfigDataFromFlags() failed: %v", err)
	}
	want := []ProjectConfigData{{
		CustomerName:                  "alpha",
		CustomerId:                    1,
		ProjectName:                   "proj_one",
		ProjectId:                     10,
		Contact:                       "alpha@example.com",
		CustomerExperimentsNamespaces: []interface{}{},
		ProjectExperimentsNamespaces:  []interface{}{},
		ProjectConfigFile: &config.ProjectConfigFile{
			MetricDefinitions: []*config.MetricDefinition{{
				CustomerId: 1,
				ProjectId:  10,
				Id:         1,
				MetricName: "MetricOne",
			}},
		},
	}}
	if diff := cmp.Diff(want, got, cmp.Comparer(proto.Equal)); diff != "" {
		t.Errorf("ParseProjectConfigDataFromFlags() diff (-want +got):\n%s", diff)
	}
}

func TestGetConfigFilesListFromFlags(t *testing.T) {
	const projectsYAML = `
customers:
- customer_name: alpha
  customer_id: 1
  projects:
  - project_name: proj_one
    project_id: 10
    project_contact: alpha@example.com
`
	dir := writeTestConfigDir(t, projectsYAML, nil)

	setTestFlags(t, nil, -1, -1)
	if _, err := GetConfigFilesListFromFlags(); err == nil {
		t.Errorf("GetConfigFilesListFromFlags() with empty config_dir = nil err, want error")
	}

	setTestFlags(t, []string{dir}, -1, -1)
	got, err := GetConfigFilesListFromFlags()
	if err != nil {
		t.Fatalf("GetConfigFilesListFromFlags() failed: %v", err)
	}
	want := []string{
		filepath.Join(dir, "projects.yaml"),
		filepath.Join(dir, "alpha", "proj_one", "metrics.yaml"),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GetConfigFilesListFromFlags() diff (-want +got):\n%s", diff)
	}
}
