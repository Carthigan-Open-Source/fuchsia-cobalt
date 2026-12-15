// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"regexp"
)

var (
	skipCompatCheckPattern = regexp.MustCompile(`(?m:^COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE *= *(1|yes|true|ok)$)`)
	assertEqualPattern     = regexp.MustCompile(`(?m:^COBALT_ASSERT_EQUAL_REGISTRY *= *(1|yes|true|ok)[ \t]*\r?$)`)
)

// ShouldSkipCompatibilityChecks reports whether commitMsg opts out of
// backwards-compatibility checks.
func ShouldSkipCompatibilityChecks(commitMsg string) bool {
	return skipCompatCheckPattern.MatchString(commitMsg)
}

// ShouldAssertEqual reports whether commitMsg requests semantic equality
// verification between the old and new compiled registries.
func ShouldAssertEqual(commitMsg string) bool {
	return assertEqualPattern.MatchString(commitMsg)
}
