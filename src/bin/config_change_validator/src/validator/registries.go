// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"config"
	"fmt"
)

func CompareRegistries(oldRegistry, newRegistry *config.CobaltRegistry, ignoreCompatChecks bool) error {
	newCustomers := map[uint32]*config.CustomerConfig{}
	for _, cust := range newRegistry.Customers {
		newCustomers[cust.CustomerId] = cust
	}

	oldCustomers := map[uint32]*config.CustomerConfig{}
	newlyDeletedCustomerIds := map[uint32]string{}
	for _, cust := range oldRegistry.Customers {
		oldCustomers[cust.CustomerId] = cust
		_, ok := newCustomers[cust.CustomerId]
		if !ok {
			newlyDeletedCustomerIds[cust.CustomerId] = cust.CustomerName
		}
	}

	for id, oldCust := range oldCustomers {
		newCust, ok := newCustomers[id]
		if ok {
			err := CompareCustomers(oldCust, newCust, ignoreCompatChecks)
			if err != nil {
				return fmt.Errorf("for customer '%s' (ID %d): %v", oldCust.CustomerName, id, err)
			}
		}
	}

	for id, newCust := range newCustomers {
		if _, ok := oldCustomers[id]; !ok {
			err := CompareCustomers(&config.CustomerConfig{}, newCust, ignoreCompatChecks)
			if err != nil {
				return fmt.Errorf("for customer '%s' (ID %d): %v", newCust.CustomerName, id, err)
			}
		}
	}

	for newlyDeletedCustomerId, newlyDeletedCustomerName := range newlyDeletedCustomerIds {
		found := false
		for _, deletedCustomerId := range newRegistry.DeletedCustomerIds {
			if deletedCustomerId == newlyDeletedCustomerId {
				found = true
				break
			}
		}
		if !found && !ignoreCompatChecks {
			return fmt.Errorf("for customer '%s' (ID %d): the deleted customer's ID must be added to the deleted_customer_ids for the registry (if all projects were deleted, you must also delete the customer from the YAML)", newlyDeletedCustomerName, newlyDeletedCustomerId)
		}
	}

	if !ignoreCompatChecks {
		for _, oldDeletedId := range oldRegistry.DeletedCustomerIds {
			found := false
			for _, newDeletedId := range newRegistry.DeletedCustomerIds {
				if oldDeletedId == newDeletedId {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("previously deleted customer ID %d is missing from deleted_customer_ids", oldDeletedId)
			}
		}
	}

	return nil
}
