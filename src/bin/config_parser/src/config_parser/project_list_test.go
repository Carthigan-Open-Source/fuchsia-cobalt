// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package config_parser

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"gopkg.in/yaml.v2"
)

// Basic test case for parseCustomerList.
func TestParseCustomerList(t *testing.T) {
	y := `
customers:
- customer_name: fuchsia
  customer_id: 20
  projects:
  - project_name: ledger
    project_contact: ben
    project_id: 10
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
- customer_name: test_project
  customer_id: 25
  experiments_namespaces: ["black.green.yellow"]
  projects:
  - project_name: ledger
    project_id: 10
    project_contact: ben
  deleted_project_ids: [11, 1]
- customer_name: test_project2
  customer_id: 26
  experiments_namespaces: ["white.green.yellow"]
  projects:
  - project_name: ledger2
    project_id: 11
    project_contact: maria
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
  - project_name: ledger3
    project_id: 12
    project_contact: maria
  deleted_project_ids: [10]
`

	e := []ProjectConfigData{
		{
			CustomerName:                  "fuchsia",
			CustomerId:                    20,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
		},
		{
			CustomerName:                  "test_project",
			CustomerId:                    25,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{"black.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{11, 1},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger2",
			ProjectId:                     11,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
			DeletedProjectIds:             []uint32{10},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger3",
			ProjectId:                     12,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{10},
		},
	}

	l := []ProjectConfigData{}
	if err := parseCustomerList(y, &l); err != nil {
		t.Error(err)
	}

	if !cmp.Equal(e, l, cmp.Comparer(proto.Equal)) {
		t.Errorf("%v != %v", e, l)
	}
}

// Basic test case for parseCustomerList using the legacy format.
// TODO(b/298263687): Remove this when the legacy format is no longer used.
func TestParseCustomerListLegacy(t *testing.T) {
	y := `
- customer_name: fuchsia
  customer_id: 20
  projects:
  - project_name: ledger
    project_contact: ben
    project_id: 10
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
- customer_name: test_project
  customer_id: 25
  experiments_namespaces: ["black.green.yellow"]
  projects:
  - project_name: ledger
    project_id: 10
    project_contact: ben
  deleted_project_ids: [11, 1]
- customer_name: test_project2
  customer_id: 26
  experiments_namespaces: ["white.green.yellow"]
  projects:
  - project_name: ledger2
    project_id: 11
    project_contact: maria
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
  - project_name: ledger3
    project_id: 12
    project_contact: maria
  deleted_project_ids: [10]
`

	e := []ProjectConfigData{
		{
			CustomerName:                  "fuchsia",
			CustomerId:                    20,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
		},
		{
			CustomerName:                  "test_project",
			CustomerId:                    25,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{"black.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{11, 1},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger2",
			ProjectId:                     11,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
			DeletedProjectIds:             []uint32{10},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger3",
			ProjectId:                     12,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{10},
		},
	}

	l := []ProjectConfigData{}
	if err := parseCustomerList(y, &l); err != nil {
		t.Error(err)
	}

	if !cmp.Equal(e, l, cmp.Comparer(proto.Equal)) {
		t.Errorf("%v != %v", e, l)
	}
}

// Tests that duplicated customer project_names and ids result in errors.
func TestParseCustomerListDuplicateValues(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if a duplicate customer project_name is used.
	y = `
customers:
- customer_name: fuchsia
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
- customer_name: fuchsia
  customer_id: 11
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer list with duplicate customer project_names.")
	}

	// Checks that an error is returned if a duplicate customer id is used.
	y = `
customers:
- customer_name: fuchsia
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
- customer_name: test_project
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer list with duplicate customer ids.")
	}
}

// Tests that duplicated customer project_names and ids result in errors using the legacy format.
// TODO(b/298263687): Remove this when the legacy format is no longer used.
func TestParseCustomerListDuplicateValuesLegacy(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if a duplicate customer project_name is used.
	y = `
- customer_name: fuchsia
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
- customer_name: fuchsia
  customer_id: 11
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer list with duplicate customer project_names.")
	}

	// Checks that an error is returned if a duplicate customer id is used.
	y = `
- customer_name: fuchsia
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
- customer_name: test_project
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer list with duplicate customer ids.")
	}
}

// Tests that deleted customer IDs are parsed.
func TestParseCustomerListDeletedCustomerIds(t *testing.T) {
	y := `
customers:
- customer_name: fuchsia
  customer_id: 20
  projects:
  - project_name: ledger
    project_contact: ben
    project_id: 10
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
- customer_name: test_project
  customer_id: 25
  experiments_namespaces: ["black.green.yellow"]
  projects:
  - project_name: ledger
    project_id: 10
    project_contact: ben
  deleted_project_ids: [11, 1]
- customer_name: test_project2
  customer_id: 26
  experiments_namespaces: ["white.green.yellow"]
  projects:
  - project_name: ledger2
    project_id: 11
    project_contact: maria
    experiments_namespaces: ["red.green.yellow", "blue.green.yellow"]
  - project_name: ledger3
    project_id: 12
    project_contact: maria
  deleted_project_ids: [10]
deleted_customer_ids: [100, 101, 102]
`

	e := []ProjectConfigData{
		{
			CustomerName:                  "fuchsia",
			CustomerId:                    20,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
		},
		{
			CustomerName:                  "test_project",
			CustomerId:                    25,
			ProjectName:                   "ledger",
			ProjectId:                     10,
			Contact:                       "ben",
			CustomerExperimentsNamespaces: []interface{}{"black.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{11, 1},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger2",
			ProjectId:                     11,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{"red.green.yellow", "blue.green.yellow"},
			DeletedProjectIds:             []uint32{10},
		},
		{
			CustomerName:                  "test_project2",
			CustomerId:                    26,
			ProjectName:                   "ledger3",
			ProjectId:                     12,
			Contact:                       "maria",
			CustomerExperimentsNamespaces: []interface{}{"white.green.yellow"},
			ProjectExperimentsNamespaces:  []interface{}{},
			DeletedProjectIds:             []uint32{10},
		},
		{
			CustomerId:        100,
			IsDeletedCustomer: true,
		},
		{
			CustomerId:        101,
			IsDeletedCustomer: true,
		},
		{
			CustomerId:        102,
			IsDeletedCustomer: true,
		},
	}

	l := []ProjectConfigData{}
	if err := parseCustomerList(y, &l); err != nil {
		t.Error(err)
	}

	if !cmp.Equal(e, l, cmp.Comparer(proto.Equal)) {
		t.Errorf("%v != %v", e, l)
	}
}

// Tests the customer project_name validation logic.
func TestParseCustomerListNameValidation(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if no customer project_name is specified.
	y = `
customers:
- customer_id: 20
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer without a project_name.")
	}

	// Checks that an error is returned if the customer project_name has an invalid type.
	y = `
customers:
- customer_name: 20
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with invalid project_name type.")
	}

	// Checks that an error is returned if a project_name is invalid.
	y = `
customers:
- customer_name: hello world
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with invalid project_name.")
	}
}

// Tests the customer project_name validation logic using the legacy format.
// TODO(b/298263687): Remove this when the legacy format is no longer used.
func TestParseCustomerListNameValidationLegacy(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if no customer project_name is specified.
	y = `
- customer_id: 20
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer without a project_name.")
	}

	// Checks that an error is returned if the customer project_name has an invalid type.
	y = `
- customer_name: 20
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with invalid project_name type.")
	}

	// Checks that an error is returned if a project_name is invalid.
	y = `
- customer_name: hello world
  customer_id: 10
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with invalid project_name.")
	}
}

// Tests the customer id validation logic.
func TestParseCustomerListIdValidation(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if no customer id is specified.
	y = `
customers:
- customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer without an id.")
	}

	// Checks that an error is returned if a non-numeric customer id is specified.
	y = `
customers:
- customer_id: fuchsia
  customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with non-numeric id.")
	}

	// Checks that an error is returned if a negative customer id is specified.
	y = `
customers:
- customer_id: -10
  customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with negative id.")
	}
}

// Tests the customer id validation logic using the legacy format.
// TODO(b/298263687): Remove this when the legacy format is no longer used.
func TestParseCustomerListIdValidationLegacy(t *testing.T) {
	var y string
	l := []ProjectConfigData{}

	// Checks that an error is returned if no customer id is specified.
	y = `
- customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer without an id.")
	}

	// Checks that an error is returned if a non-numeric customer id is specified.
	y = `
- customer_id: fuchsia
  customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with non-numeric id.")
	}

	// Checks that an error is returned if a negative customer id is specified.
	y = `
- customer_id: -10
  customer_name: fuchsia
  projects:
  - project_name: ledger
    project_contact: ben
`

	if err := parseCustomerList(y, &l); err == nil {
		t.Error("Accepted customer with negative id.")
	}
}

// Allows tests to specify input data in yaml when testing populateProjectList.
func parseProjectListForTest(content string, l *[]ProjectConfigData) (err error) {
	var y []interface{}
	if err := yaml.Unmarshal([]byte(content), &y); err != nil {
		panic(err)
	}

	return populateProjectListFromInterface(y, l)
}

// Basic test case for populateProjectList.
func TestPopulateProjectList(t *testing.T) {
	y := `
- project_name: ledger
  project_contact: ben,etienne
  project_id: 10
- project_name: zircon
  project_id: 20
  project_contact: yvonne
`

	l := []ProjectConfigData{}
	if err := parseProjectListForTest(y, &l); err != nil {
		t.Error(err)
	}

	e := []ProjectConfigData{
		{
			ProjectName:                  "ledger",
			ProjectId:                    10,
			Contact:                      "ben,etienne",
			ProjectExperimentsNamespaces: []interface{}{},
		},
		{
			ProjectName:                  "zircon",
			ProjectId:                    20,
			Contact:                      "yvonne",
			ProjectExperimentsNamespaces: []interface{}{},
		},
	}
	if !cmp.Equal(e, l, cmp.Comparer(proto.Equal)) {
		t.Errorf("%v != %v", e, l)
	}
}

// Test duplicate project project_name or id validation logic.
func TestDuplicateProjectValuesValidation(t *testing.T) {
	var y string
	var l []ProjectConfigData
	// Checks that an error is returned if a project_name is duplicated.
	y = `
- project_name: ledger
  project_contact: ben
- project_name: ledger
  project_contact: yvonne
`

	l = []ProjectConfigData{}
	if err := parseProjectListForTest(y, &l); err == nil {
		t.Errorf("Accepted list with duplicate project project_name.")
	}
}

// Allows tests to specify inputs in yaml when testing populateProjectConfigData.
func parseProjectConfigDataForTest(content string, c *ProjectConfigData) (err error) {
	var y map[string]interface{}
	if err := yaml.Unmarshal([]byte(content), &y); err != nil {
		panic(err)
	}

	return populateProjectConfigDataLegacy(y, c)
}

// Checks validation for the project_name field.
func TestPopulateProjectListNameValidation(t *testing.T) {
	var y string
	var c ProjectConfigData
	// Checks that an error is returned if a project_name is the wrong type.
	y = `
project_name: 10
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project with numeric project_name.")
	}

	// Checks that an error is returned if a project_name is invalid.
	y = `
project_name: hello world
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project with invalid project_name.")
	}

	// Checks that an error is returned if no project_name is provided for a project.
	y = `
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project without project_name.")
	}
}

// Checks validation for the id field.
func TestPopulateProjectListIdValidation(t *testing.T) {
	var y string
	var c ProjectConfigData

	// Checks that an error is returned if the id missing.
	y = `
project_name: ledger
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project without id.")
	}

	// Checks that Cobalt version 1 projects without an id are accepted.
	y = `
project_name: ledger
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted a project without an ID")
	}

	// Checks that an error is returned if the id is an invalid type.
	y = `
project_name: ledger
project_id: ledger
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project with non-integer id.")
	}

	// Checks that an error is returned if the id is negative.
	y = `
project_name: ledger
project_id: -10
project_contact: ben
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project with negative id.")
	}
}

// Checks validation for the project_contact field.
func TestPopulateProjectListContactValidation(t *testing.T) {
	var y string
	var c ProjectConfigData

	// Checks that an error is returned if a project_contact is the wrong type.
	y = `
project_name: ledger
project_id: 1
project_contact: 10
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project with numeric project_contact.")
	}

	// Checks that an error is returned if a project_contact is missing.
	y = `
project_name: ledger
project_id: 10
`
	c = ProjectConfigData{}
	if err := parseProjectConfigDataForTest(y, &c); err == nil {
		t.Errorf("Accepted project without project_contact.")
	}
}
