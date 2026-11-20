// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package source_generator

import (
	"config"
	"strings"
	"testing"
)

func TestGetOutputFormatter(t *testing.T) {
	formats := []string{"bin", "b64", "cpp", "dart", "rust", "go", "java", "json"}

	for _, format := range formats {
		outputFormatter, err := getOutputFormatter(format, "ns", "package", "varName", generatorOptions{}, "")
		if outputFormatter == nil {
			t.Errorf("Unexpected nil output formatter for format %v", format)
		}
		if err != nil {
			t.Errorf("Unexpected error for format %v: %v", format, err)
		}
	}

	outputFormatter, err := getOutputFormatter("invalid_format", "ns", "package", "varName", generatorOptions{}, "")
	if outputFormatter != nil {
		t.Errorf("Unexpectedly got an output formatter.")
	}
	if err == nil {
		t.Errorf("Unexpectedly did not get an error.")
	}
}

func TestGetOutputFormatter_ConfigBase64(t *testing.T) {
	options, err := newGeneratorOptions("generate-config-base64", "")
	if err != nil {
		t.Fatalf("newGeneratorOptions(%q, %q) unexpected error: %v", "generate-config-base64", "", err)
	}
	reg := &config.CobaltRegistry{
		Customers: []*config.CustomerConfig{
			{
				CustomerName: "the_customer",
				CustomerId:   10,
				Projects: []*config.ProjectConfig{
					{
						ProjectName: "the_project",
						ProjectId:   5,
					},
				},
			},
		},
	}

	b64Bytes, err := Base64Output(reg, reg)
	if err != nil {
		t.Fatalf("Base64Output() unexpected error: %v", err)
	}
	wantBase64 := string(b64Bytes)

	tests := []struct {
		format      string
		wantDecl    string
		wantPresent bool
	}{
		{format: "cpp", wantDecl: "kConfig[]", wantPresent: true},
		{format: "dart", wantDecl: "const String config =", wantPresent: true},
		{format: "go", wantDecl: "const Config string =", wantPresent: true},
		{format: "rust", wantDecl: "pub const CONFIG: &str =", wantPresent: true},
		{format: "java", wantPresent: false},
	}

	for _, tc := range tests {
		t.Run(tc.format, func(t *testing.T) {
			formatter, err := getOutputFormatter(tc.format, "ns", "pkg", "config", *options, "golden")
			if err != nil {
				t.Fatalf("getOutputFormatter(%q, \"ns\", \"pkg\", \"config\", options, \"golden\") unexpected error: %v", tc.format, err)
			}
			outBytes, err := formatter(reg, reg)
			if err != nil {
				t.Fatalf("formatter(%q) unexpected error: %v", tc.format, err)
			}
			out := string(outBytes)
			if got := strings.Contains(out, wantBase64); got != tc.wantPresent {
				t.Errorf("strings.Contains(output(%q), wantBase64) = %v, want %v; output:\n%s", tc.format, got, tc.wantPresent, out)
			}
			if tc.wantDecl != "" && !strings.Contains(out, tc.wantDecl) {
				t.Errorf("strings.Contains(output(%q), %q) = false, want true; output:\n%s", tc.format, tc.wantDecl, out)
			}
		})
	}
}
