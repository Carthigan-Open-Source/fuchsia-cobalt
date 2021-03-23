package config_parser

import (
	"config"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// FilterHideOnClient recursively traverses the argument and unsets the values
// of fields which are annotated with `(cobalt_options).hide_on_client = true`.
func FilterHideOnClient(c *config.CobaltRegistry) {
	redact(c.ProtoReflect())
}

// Adapted from https://blog.golang.org/protobuf-apiv2.
func redact(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if options, ok := fd.Options().(*descriptorpb.FieldOptions); ok {
			if options, ok := proto.GetExtension(options, config.E_CobaltOptions).(*config.CobaltOptions); ok {
				if options != nil && options.HideOnClient {
					m.Clear(fd)
				}
			}
		}

		switch fd.Kind() {
		case protoreflect.MessageKind, protoreflect.GroupKind:
			if !fd.IsList() && !fd.IsMap() {
				redact(v.Message())
			}
		}

		return true
	})
}
