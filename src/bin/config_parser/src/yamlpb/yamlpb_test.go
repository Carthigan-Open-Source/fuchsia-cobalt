// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package yamlpb

import (
	test_pb "config/config_parser/src/yamlpb"
	"github.com/golang/glog"
	"google.golang.org/protobuf/proto"
	"reflect"
	"testing"
)

// The try-bots expect glog to be imported, but we do not use it.
var _ = glog.Info

// Test that toStrMap accepts valid input.
func TestToStrMapValid(t *testing.T) {
	i := map[interface{}]interface{}{
		"str_key": "str_value",
		"int_key": 10,
		5:         20.5,
		20:        []int{1, 2, 3},
		"dict": map[interface{}]interface{}{
			5: 10,
		},
	}

	o, err := toJsonCompatibleValue(i)
	if err != nil {
		t.Error(err)
	}

	e := map[string]interface{}{
		"str_key": "str_value",
		"int_key": 10,
		"5":       20.5,
		"20":      []int{1, 2, 3},
		"dict": map[string]interface{}{
			"5": 10,
		},
	}

	if !reflect.DeepEqual(o, e) {
		t.Errorf("%v != %v", o, e)
	}
}

// Test that toStrMap rejects invalid input.
func TestToStrMapInvalidKey(t *testing.T) {
	i := map[interface{}]interface{}{
		5.5: "this is messed up",
	}

	_, err := toJsonCompatibleValue(i)
	if err == nil {
		t.Error("Invalid key accepted by toJsonCompatibleValue!")
	}
}

// Test that toStrMap rejects invalid input in a nested map.
func TestToStrMapNestedInvalidKey(t *testing.T) {
	i := map[interface{}]interface{}{
		"dict": map[interface{}]interface{}{
			5.5: 10,
		},
	}

	_, err := toJsonCompatibleValue(i)
	if err == nil {
		t.Error("Invalid key in nested map accepted by toJsonCompatibleValue!")
	}
}

// We test unmarshaling a protobuf from a YAML string to a protobuf message.
func TestUnmarshalString(t *testing.T) {
	s := `
uint32_v: 10
float_v: 0.3
string_v: hello
bool_v: false
enum_v: VAL0
nested_v:
  uint32_v: 1
uint32_r:
- 5
- 10
- 20
nested_r:
- uint32_v: 5
- uint32_v: 10
- uint32_v: 20
second_oneof:
  string_v: something
`
	m := test_pb.TestMessage{}
	if err := UnmarshalString(s, &m); err != nil {
		t.Error(err)
	}

	e := test_pb.TestMessage{
		Uint32V: 10,
		FloatV:  0.3,
		StringV: "hello",
		BoolV:   false,
		EnumV:   test_pb.TestEnum_VAL0,
		NestedV: &test_pb.NestedTestMessage{Uint32V: 1},
		Uint32R: []uint32{5, 10, 20},
		NestedR: []*test_pb.NestedTestMessage{
			{Uint32V: 5},
			{Uint32V: 10},
			{Uint32V: 20},
		},
		NestedOneof: &test_pb.TestMessage_SecondOneof{
			&test_pb.OtherNestedTestMessage{StringV: "something"},
		},
	}
	if !proto.Equal(&m, &e) {
		t.Errorf("%v != %v", m, e)
	}
}

// We test marshaling a protobuf message to a YAML string and a roundtrip
// through marshaling and unmarshaling.
func TestMarshalString(t *testing.T) {
	m := test_pb.TestMessage{
		Uint32V: 10,
		FloatV:  0.3,
		StringV: "hello",
		BoolV:   false,
		EnumV:   test_pb.TestEnum_VAL0,
		NestedV: &test_pb.NestedTestMessage{Uint32V: 1},
		Uint32R: []uint32{5, 10, 20},
		NestedR: []*test_pb.NestedTestMessage{
			{Uint32V: 5},
			{Uint32V: 10},
			{Uint32V: 20},
		},
		NestedOneof: &test_pb.TestMessage_SecondOneof{
			&test_pb.OtherNestedTestMessage{StringV: "something"},
		},
	}

	y, err := MarshalString(&m)
	if err != nil {
		t.Error(err)
	}

	r := test_pb.TestMessage{}
	if err := UnmarshalString(y, &r); err != nil {
		t.Error(err)
	}

	if !proto.Equal(&m, &r) {
		t.Errorf("yamlpb roundtrip failed: %v != %v", m, r)
	}
}

// We test unmarshaling a protobuf from a YAML string containing a YAML anchor.
func TestUnmarshalStringWithAnchor(t *testing.T) {
	s := `
nested_r:
- &anchor_nested_r
  uint32_v: 5
- uint32_v: 7
- *anchor_nested_r
`

	m := test_pb.TestMessage{}
	if err := UnmarshalString(s, &m); err != nil {
		t.Error(err)
	}

	e := test_pb.TestMessage{
		NestedR: []*test_pb.NestedTestMessage{
			{Uint32V: 5},
			{Uint32V: 7},
			{Uint32V: 5},
		},
	}
	if !proto.Equal(&m, &e) {
		t.Errorf("%v != %v", m, e)
	}
}

// We test unmarshaling a protobuf from a YAML string containing a YAML alias.
func TestUnmarshalStringWithAlias(t *testing.T) {
	s := `
uint32_r:
- &num_alias 10
- 5
- *num_alias
`

	m := test_pb.TestMessage{}
	if err := UnmarshalString(s, &m); err != nil {
		t.Error(err)
	}

	e := test_pb.TestMessage{
		Uint32R: []uint32{10, 5, 10},
	}
	if !proto.Equal(&m, &e) {
		t.Errorf("%v != %v", m, e)
	}
}

func TestUnmarshalStringWithDuplicateEntry(t *testing.T) {
	s := `
uint32_v: 11
uint32_v: 12
  `

	m := test_pb.TestMessage{}
	if err := UnmarshalString(s, &m); err == nil {
		t.Error("No error returned when unmarshalling string with duplicate keys.")
	}
}

// UnmarshalToMap followed by UnmarshalMap gives the same message as
// UnmarshalString.
func TestUnmarshalToMapThenUnmarshalMap(t *testing.T) {
	s := `
uint32_v: 10
nested_r:
- uint32_v: 5
second_oneof:
  string_v: something
`
	v, err := UnmarshalToMap(s)
	if err != nil {
		t.Fatalf("UnmarshalToMap(%q) error = %v", s, err)
	}
	got := test_pb.TestMessage{}
	if err := UnmarshalMap(v, &got); err != nil {
		t.Fatalf("UnmarshalMap(%v) error = %v", v, err)
	}
	want := test_pb.TestMessage{}
	if err := UnmarshalString(s, &want); err != nil {
		t.Fatalf("UnmarshalString(%q) error = %v", s, err)
	}
	if !proto.Equal(&got, &want) {
		t.Errorf("UnmarshalMap(%v) = %v, want %v (the UnmarshalString result)", v, &got, &want)
	}
}

// Input that UnmarshalString also rejects: empty and comment-only YAML, a
// top-level list, and duplicate keys.
func TestUnmarshalToMapRejectsNonMappingInput(t *testing.T) {
	tests := []struct {
		name string
		yaml string
	}{
		{name: "empty", yaml: ""},
		{name: "comment_only", yaml: "# nothing here\n"},
		{name: "top_level_list", yaml: "- 1\n- 2\n"},
		{name: "duplicate_key", yaml: "uint32_v: 11\nuint32_v: 12\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if v, err := UnmarshalToMap(tc.yaml); err == nil {
				t.Errorf("UnmarshalToMap(%q) = %v, want an error", tc.yaml, v)
			}
		})
	}
}

// UnmarshalMap rejects fields the message doesn't define, like UnmarshalString.
func TestUnmarshalMapRejectsUnknownField(t *testing.T) {
	in := map[string]any{"not_a_field": 1}
	m := test_pb.TestMessage{}
	if err := UnmarshalMap(in, &m); err == nil {
		t.Errorf("UnmarshalMap(%v) = nil, want an error for an unknown field", in)
	}
}

// Proto field names pass at every level, and keys that aren't fields are left
// for UnmarshalMap to reject.
func TestRejectJSONFieldNamesAcceptsProtoNames(t *testing.T) {
	in := map[string]any{
		"uint32_v":     1,
		"nested_v":     map[string]any{"uint32_v": 2},
		"nested_r":     []any{map[string]any{"uint32_v": 3}},
		"nested_m":     map[string]any{"a": map[string]any{"uint32_v": 4}},
		"second_oneof": map[string]any{"string_v": "oneof"},
		"not_a_field":  map[string]any{"uint32V": 5},
	}
	if err := RejectJSONFieldNames(in, (&test_pb.TestMessage{}).ProtoReflect().Descriptor()); err != nil {
		t.Errorf("RejectJSONFieldNames(%v) = %v, want nil", in, err)
	}
}

func TestRejectJSONFieldNamesRejectsJSONNames(t *testing.T) {
	tests := []struct {
		name    string
		in      map[string]any
		wantErr string
	}{
		{
			name:    "top_level",
			in:      map[string]any{"uint32V": 1},
			wantErr: `use the proto field name "uint32_v", not "uint32V"`,
		},
		{
			name:    "nested_message",
			in:      map[string]any{"nested_v": map[string]any{"uint32V": 2}},
			wantErr: `nested_v: use the proto field name "uint32_v", not "uint32V"`,
		},
		{
			name:    "repeated_message",
			in:      map[string]any{"nested_r": []any{map[string]any{"uint32_v": 3}, map[string]any{"uint32V": 3}}},
			wantErr: `nested_r[1]: use the proto field name "uint32_v", not "uint32V"`,
		},
		{
			name:    "message_valued_map",
			in:      map[string]any{"nested_m": map[string]any{"a": map[string]any{"uint32V": 4}}},
			wantErr: `nested_m["a"]: use the proto field name "uint32_v", not "uint32V"`,
		},
		{
			name:    "oneof_message",
			in:      map[string]any{"secondOneof": map[string]any{"string_v": "oneof"}},
			wantErr: `use the proto field name "second_oneof", not "secondOneof"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RejectJSONFieldNames(tt.in, (&test_pb.TestMessage{}).ProtoReflect().Descriptor())
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("RejectJSONFieldNames(%s) = %v, want %q", tt.name, err, tt.wantErr)
			}
		})
	}
}
