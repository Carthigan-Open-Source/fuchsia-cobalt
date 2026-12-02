// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// This file contains flag definitions for the config_parser package as well
// as functions that parse registry configurations and list config files from
// those flags.

package config_parser

import (
	"errors"
	"flag"
	"fmt"
)

var (
	configDirs flagList
	customerId = flag.Int64("customer_id", -1, "Customer Id for the config to be read. Must be set if and only if 'config_file' is set.")
	projectId  = flag.Int64("project_id", -1, "Project Id for the config to be read. Must be set if and only if 'config_file' is set.")
)

type flagList []string

func (f *flagList) String() string {
	return fmt.Sprintf("%q", *f)
}

func (f *flagList) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// Initialization function that is run before any main().
func init() {
	flag.Var(&configDirs, "config_dir", "Required. Directory containing the config, can be specified multiple times.")
}

// ParseProjectConfigDataFromFlags uses the specified flags to find the
// specified registry, read and parse it.
func ParseProjectConfigDataFromFlags() ([]ProjectConfigData, error) {
	return parseProjectConfigDataFromDirs(configDirs, *customerId, *projectId)
}

// GetConfigFilesListFromFlags returns a list of all the files that comprise
// the registry being parsed. This can be used to generate a depfile.
func GetConfigFilesListFromFlags() ([]string, error) {
	return configFilesFromDirs(configDirs)
}

func checkConfigDirs(dirs []string) error {
	if len(dirs) == 0 {
		return errors.New("one or more 'config_dir' must be set")
	}
	return nil
}

// appendNewCustomers adds newConfigs to configs after verifying that none of
// their customer IDs collide with existingCustomers.
func appendNewCustomers(existingCustomers map[uint32]string, configs []ProjectConfigData, newConfigs ...ProjectConfigData) (map[uint32]string, []ProjectConfigData, error) {
	if existingCustomers == nil {
		existingCustomers = make(map[uint32]string)
	}
	for _, cfg := range newConfigs {
		if customerName, ok := existingCustomers[cfg.CustomerId]; ok {
			return nil, nil, fmt.Errorf("duplicate customer ID %d for customers %q and %q", cfg.CustomerId, customerName, cfg.CustomerName)
		}
	}
	configs = append(configs, newConfigs...)
	for _, cfg := range newConfigs {
		existingCustomers[cfg.CustomerId] = cfg.CustomerName
	}
	return existingCustomers, configs, nil
}

// parseProjectConfigDataFromDirs parses project configs across dirs. When both
// customerID and projectID are non-negative, it searches dirs for that project
// (tolerating per-dir misses if at least one dir matches, while rejecting
// duplicate customer IDs). Otherwise, it reads all projects from every dir and
// returns on the first read or duplicate-customer error.
func parseProjectConfigDataFromDirs(dirs []string, customerID, projectID int64) ([]ProjectConfigData, error) {
	if err := checkConfigDirs(dirs); err != nil {
		return nil, err
	}

	existingCustomers := make(map[uint32]string)
	var configs []ProjectConfigData
	if customerID >= 0 && projectID >= 0 {
		var lastErr error
		found := false
		for _, configDir := range dirs {
			pc, err := ReadProjectConfigDataFromDir(configDir, uint32(customerID), uint32(projectID))
			if err != nil {
				lastErr = err
				continue
			}
			if existingCustomers, configs, err = appendNewCustomers(existingCustomers, configs, pc); err != nil {
				return nil, err
			}
			found = true
		}
		if !found {
			return nil, lastErr
		}
		return configs, nil
	}

	for _, configDir := range dirs {
		dirConfigs, err := ReadConfigFromDir(configDir)
		if err != nil {
			return nil, err
		}
		if existingCustomers, configs, err = appendNewCustomers(existingCustomers, configs, dirConfigs...); err != nil {
			return nil, err
		}
	}
	return configs, nil
}

func configFilesFromDirs(dirs []string) ([]string, error) {
	if err := checkConfigDirs(dirs); err != nil {
		return nil, err
	}
	var files []string
	for _, configDir := range dirs {
		dirFiles, err := GetConfigFilesListFromConfigDir(configDir)
		if err != nil {
			return nil, err
		}
		files = append(files, dirFiles...)
	}
	return files, nil
}
