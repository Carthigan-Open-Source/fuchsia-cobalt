// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package validator

import (
	"testing"

	"github.com/golang/glog"
)

// The try-bots expect glog to be imported, but we do not use it.
var _ = glog.Info

var compatTests = []struct {
	name string
	msg  string
	skip bool
}{
	{"Normal", "A Commit message body", false},
	{"EscapeHatch(1)", "COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE=1", true},
	{"EscapeHatch(yes)", "COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE= yes", true},
	{"EscapeHatch(true)", "COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE =true", true},
	{"EscapeHatch(ok)", "COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE  =  ok", true},
	{"NotOnItsOwnLine", ".. COBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE  =  ok ..", false},
	{"MultilineNoEscape", "Line 1\nLine 2\nLine 3", false},
	{"MultilineEscape", "Line 1\nLine 2\nLine 3\nCOBALT_BACKWARDS_INCOMPATIBLE_CHANGE_DATA_CORRUPTION_POSSIBLE=1", true},
}

func TestShouldSkipCompatibilityChecks(t *testing.T) {
	for _, tt := range compatTests {
		t.Run(tt.name, func(t *testing.T) {
			r := ShouldSkipCompatibilityChecks(tt.msg)
			if r != tt.skip {
				t.Errorf("Got %v, want %v", r, tt.skip)
			}
		})
	}
}

func TestShouldAssertEqual(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"Normal", "A Commit message body", false},
		{"AssertEqual(1)", "COBALT_ASSERT_EQUAL_REGISTRY=1", true},
		{"AssertEqual(yes)", "COBALT_ASSERT_EQUAL_REGISTRY= yes", true},
		{"AssertEqual(true)", "COBALT_ASSERT_EQUAL_REGISTRY =true", true},
		{"AssertEqual(ok)", "COBALT_ASSERT_EQUAL_REGISTRY  =  ok", true},
		{"NotOnItsOwnLine", ".. COBALT_ASSERT_EQUAL_REGISTRY=true ..", false},
		{"TrailingText", "COBALT_ASSERT_EQUAL_REGISTRY=true extra", false},
		{"TrailingSpaces", "COBALT_ASSERT_EQUAL_REGISTRY=true   ", true},
		{"TrailingTab", "COBALT_ASSERT_EQUAL_REGISTRY=true\t", true},
		{"TrailingCRLF", "Refactor metrics.yaml\r\n\r\nCOBALT_ASSERT_EQUAL_REGISTRY=true \r\n", true},
		{"MultilineAssertEqual", "Refactor metrics.yaml\n\nCOBALT_ASSERT_EQUAL_REGISTRY = true\nBug: b/579556045", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldAssertEqual(tt.msg); got != tt.want {
				t.Errorf("ShouldAssertEqual(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}
