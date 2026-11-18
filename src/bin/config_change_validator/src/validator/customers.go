// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"fmt"
)

func CompareCustomers(oldCfg, newCfg *config.CustomerConfig, ignoreCompatChecks bool) error {
	newProjects := map[uint32]*config.ProjectConfig{}
	for _, proj := range newCfg.Projects {
		newProjects[proj.ProjectId] = proj
	}

	oldProjects := map[uint32]*config.ProjectConfig{}
	newlyDeletedProjectIds := map[uint32]string{}
	for _, proj := range oldCfg.Projects {
		oldProjects[proj.ProjectId] = proj
		_, ok := newProjects[proj.ProjectId]
		if !ok {
			newlyDeletedProjectIds[proj.ProjectId] = proj.ProjectName
		}
	}

	for id, oldProj := range oldProjects {
		newProj, ok := newProjects[id]
		if ok {
			err := CompareProjects(oldProj, newProj, ignoreCompatChecks)
			if err != nil {
				return fmt.Errorf("for project '%s' (ID %d): %v", oldProj.ProjectName, id, err)
			}
		}
	}

	for id, newProj := range newProjects {
		if _, ok := oldProjects[id]; !ok {
			err := CompareProjects(&config.ProjectConfig{}, newProj, ignoreCompatChecks)
			if err != nil {
				return fmt.Errorf("for project '%s' (ID %d): %v", newProj.ProjectName, id, err)
			}
		}
	}

	for newlyDeletedProjectId, newlyDeletedProjectName := range newlyDeletedProjectIds {
		found := false
		for _, deletedProjectId := range newCfg.DeletedProjectIds {
			if deletedProjectId == newlyDeletedProjectId {
				found = true
				break
			}
		}
		if !found && !ignoreCompatChecks {
			return fmt.Errorf("for project '%s' (ID %d): the deleted project's ID must be added to the deleted_projects for the customer", newlyDeletedProjectName, newlyDeletedProjectId)
		}
	}

	if !ignoreCompatChecks {
		for _, oldDeletedId := range oldCfg.DeletedProjectIds {
			found := false
			for _, newDeletedId := range newCfg.DeletedProjectIds {
				if oldDeletedId == newDeletedId {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("previously deleted project ID %d is missing from deleted_project_ids", oldDeletedId)
			}
		}
	}

	return nil
}
