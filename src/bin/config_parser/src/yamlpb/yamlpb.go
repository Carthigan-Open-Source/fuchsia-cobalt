// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// This package enables unmarshaling YAML strings into protobuf messages. We do
// this by using the protojson package. We first marshal the YAML string into go
// types unsing the go-yaml package. Then, we convert those to json-compatible
// types. We then marshal this data structure to JSON and finally we use
// protojson to unmarshal that string to the protobuf message.

package yamlpb

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"gopkg.in/yaml.v2"
)

// toJsonCompatibleValue recursively converts the YAML-compatible value to a
// JSON-comptaible value if possible.
func toJsonCompatibleValue(i interface{}) (o interface{}, err error) {
	switch t := i.(type) {
	case map[interface{}]interface{}:
		return toStrMap(t)
	case []byte:
		return t, nil
	case []interface{}:
		var arr []interface{}
		for _, v := range t {
			var j interface{}
			j, err = toJsonCompatibleValue(v)
			if err != nil {
				return nil, err
			}
			arr = append(arr, j)
		}
		return arr, nil
	}
	return i, nil
}

// toStrMap creates a string-indexed map based on the provided map if possible.
// YAML supports many different kinds of indices in maps. JSON only supports
// string-indexed maps and protobuf only supports string and integer-indexed
// maps. So, we convert integer-indexed maps to string maps according to
// https://developers.google.com/protocol-buffers/docs/proto3#json
// and recursively convert values to JSON-compatible types.
func toStrMap(i map[interface{}]interface{}) (o map[string]interface{}, err error) {
	o = make(map[string]interface{})
	for k, v := range i {
		var s string
		switch t := k.(type) {
		case string:
			s = t
		case int:
			s = strconv.FormatInt(int64(t), 10)
		default:
			err = fmt.Errorf("'%v' is not a string or integer. Only string and integer keys are supported.", k)
			return nil, err
		}
		o[s], err = toJsonCompatibleValue(v)
		if err != nil {
			return nil, err
		}
	}
	return o, nil
}

// UnmarshalToMap parses a YAML string into a string-keyed, JSON-compatible map.
func UnmarshalToMap(s string) (map[string]any, error) {
	var m any
	if err := yaml.UnmarshalStrict([]byte(s), &m); err != nil {
		return nil, fmt.Errorf("cannot unmarshal yaml string: %v", err)
	}
	v, err := toJsonCompatibleValue(m)
	if err != nil {
		return nil, err
	}
	strMap, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected top-level YAML mapping, got %T", v)
	}
	return strMap, nil
}

// UnmarshalMap populates pb from a JSON-compatible map produced by UnmarshalToMap.
func UnmarshalMap(v map[string]any, pb proto.Message) error {
	j, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return protojson.Unmarshal(j, pb)
}

// RejectJSONFieldNames returns an error if any key of m is the JSON
// (camelCase) name of a field of md, such as metricDefinitions, instead of the
// field's proto name, such as metric_definitions. It checks nested messages,
// repeated messages, and message-valued maps the same way. protojson accepts
// both spellings, but code that reads the raw map before UnmarshalMap looks
// only for proto names, so a JSON name could slip past those checks. Keys that
// aren't fields of md are left for UnmarshalMap to reject as unknown.
func RejectJSONFieldNames(m map[string]any, md protoreflect.MessageDescriptor) error {
	return rejectJSONFieldNames(m, md, "")
}

func rejectJSONFieldNames(m map[string]any, md protoreflect.MessageDescriptor, path string) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := md.Fields()
	for _, key := range keys {
		fd := fields.ByName(protoreflect.Name(key))
		if fd == nil {
			if fd = fields.ByJSONName(key); fd != nil {
				err := fmt.Errorf("use the proto field name %q, not %q", fd.Name(), key)
				if path != "" {
					return fmt.Errorf("%s: %v", path, err)
				}
				return err
			}
			continue
		}
		fieldPath := key
		if path != "" {
			fieldPath = path + "." + key
		}
		if err := rejectJSONFieldNamesInValue(m[key], fd, fieldPath); err != nil {
			return err
		}
	}
	return nil
}

func rejectJSONFieldNamesInValue(v any, fd protoreflect.FieldDescriptor, path string) error {
	if fd.IsMap() {
		md := fd.MapValue().Message()
		if md == nil {
			return nil
		}
		entries, _ := v.(map[string]any)
		keys := make([]string, 0, len(entries))
		for k := range entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := rejectJSONFieldNamesInMessage(entries[k], md, fmt.Sprintf("%s[%q]", path, k)); err != nil {
				return err
			}
		}
		return nil
	}
	md := fd.Message()
	if md == nil {
		return nil
	}
	if fd.IsList() {
		items, _ := v.([]any)
		for i, item := range items {
			if err := rejectJSONFieldNamesInMessage(item, md, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		return nil
	}
	return rejectJSONFieldNamesInMessage(v, md, path)
}

func rejectJSONFieldNamesInMessage(v any, md protoreflect.MessageDescriptor, path string) error {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return rejectJSONFieldNames(m, md, path)
}

// UnmarshalString will populate the fields of a protocol buffer based on a YAML
// string.
func UnmarshalString(s string, pb proto.Message) error {
	// First, we unmarshal the yaml string into go types.
	var m interface{}
	if err := yaml.UnmarshalStrict([]byte(s), &m); err != nil {
		return fmt.Errorf("Cannot unmarshal yaml string: %v", err)
	}

	// Then, we ensure that only JSON-compatible values are used since YAML
	// is a superset of JSON.
	v, err := toJsonCompatibleValue(m)
	if err != nil {
		return err
	}

	// We marshal to JSON.
	var j []byte
	j, err = json.Marshal(v)
	if err != nil {
		return err
	}

	// And finally, we unmarshal to proto.
	if err := protojson.Unmarshal(j, pb); err != nil {
		return err
	}

	return nil
}

// MarshalString marshals a protobuf message to a YAML string.
func MarshalString(pb proto.Message) (string, error) {
	// First, we marshal proto to JSON to recover the original field names.
	// We need to do this because if we marshal the proto.Message directly to
	// YAML, it will use the mangled-for-go names.
	ma := protojson.MarshalOptions{
		UseEnumNumbers:  false,
		EmitUnpopulated: false,
		UseProtoNames:   true,
	}

	js := ma.Format(pb)

	// Then we unmarshal from JSON.
	var j interface{}
	if err := json.Unmarshal([]byte(js), &j); err != nil {
		return "", err
	}

	// Finally, we marshal to YAML.
	y, err := yaml.Marshal(j)
	if err != nil {
		return "", err
	}

	return string(y), nil
}
