// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package catalog

import (
	"slices"

	"buf.build/go/protovalidate"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Schema returns the JSON Schema of md in the protobuf JSON mapping with
// the proto field names, as protojson reads it. Messages are inlined; a
// message nested in itself is an open object at its second level.
// Output-only fields are left out; fields the request must carry
// ((buf.validate.field).required) are required, and each field is
// described by its doc comment.
func Schema(md protoreflect.MessageDescriptor) map[string]any {
	return messageSchema(md, nil)
}

func messageSchema(md protoreflect.MessageDescriptor, stack []protoreflect.FullName) map[string]any {
	if s, ok := wellKnown(md); ok {
		return s
	}
	for _, n := range stack {
		if n == md.FullName() {
			return map[string]any{"type": "object"}
		}
	}
	stack = append(stack, md.FullName())
	props := map[string]any{}
	var required []string
	fields := md.Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if outputOnly(fd) {
			continue
		}
		s := fieldSchema(fd, stack)
		if doc := comment(fd); doc != "" {
			s["description"] = doc
		}
		props[string(fd.Name())] = s
		if isRequired(fd) {
			required = append(required, string(fd.Name()))
		}
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// isRequired reports whether a request must carry fd by its validation
// rules. The REQUIRED field behavior is not enough: it applies to
// creation, not to updates through a mask.
func isRequired(fd protoreflect.FieldDescriptor) bool {
	rules, err := protovalidate.ResolveFieldRules(fd)
	return err == nil && rules.GetRequired()
}

// outputOnly reports whether the server sets fd and ignores it in
// requests.
func outputOnly(fd protoreflect.FieldDescriptor) bool {
	behavior, _ := proto.GetExtension(fd.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	return slices.Contains(behavior, annotations.FieldBehavior_OUTPUT_ONLY)
}

func fieldSchema(fd protoreflect.FieldDescriptor, stack []protoreflect.FullName) map[string]any {
	switch {
	case fd.IsMap():
		return map[string]any{"type": "object", "additionalProperties": singular(fd.MapValue(), stack)}
	case fd.IsList():
		return map[string]any{"type": "array", "items": singular(fd, stack)}
	}
	return singular(fd, stack)
}

// singular returns the schema of one value of fd.
func singular(fd protoreflect.FieldDescriptor, stack []protoreflect.FullName) map[string]any {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return map[string]any{"type": "boolean"}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return map[string]any{"type": "integer"}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		// protojson writes 64-bit integers as strings and reads both.
		return map[string]any{"type": []any{"integer", "string"}}
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return map[string]any{"type": "number"}
	case protoreflect.StringKind:
		return map[string]any{"type": "string"}
	case protoreflect.BytesKind:
		return map[string]any{"type": "string", "contentEncoding": "base64"}
	case protoreflect.EnumKind:
		return enumSchema(fd.Enum())
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return messageSchema(fd.Message(), stack)
	}
	return map[string]any{}
}

// enumSchema lists the names of ed's values but the zero one, which
// means unset.
func enumSchema(ed protoreflect.EnumDescriptor) map[string]any {
	if ed.FullName() == "google.protobuf.NullValue" {
		return map[string]any{"type": "null"}
	}
	values := ed.Values()
	names := make([]any, 0, values.Len())
	for i := range values.Len() {
		if v := values.Get(i); v.Number() != 0 {
			names = append(names, string(v.Name()))
		}
	}
	return map[string]any{"type": "string", "enum": names}
}

// wellKnown returns the schema of the well-known types protojson maps to
// something else than an object of their fields.
func wellKnown(md protoreflect.MessageDescriptor) (map[string]any, bool) {
	switch md.FullName() {
	case "google.protobuf.Timestamp":
		return map[string]any{"type": "string", "format": "date-time"}, true
	case "google.protobuf.Duration":
		return map[string]any{"type": "string", "pattern": `^-?[0-9]+(\.[0-9]{1,9})?s$`, "description": "A duration in seconds with an s suffix, such as 3600s."}, true
	case "google.protobuf.FieldMask":
		return map[string]any{"type": "string", "description": "Comma-separated field paths, such as name,description."}, true
	case "google.protobuf.Struct":
		return map[string]any{"type": "object"}, true
	case "google.protobuf.Value":
		return map[string]any{}, true
	case "google.protobuf.ListValue":
		return map[string]any{"type": "array"}, true
	case "google.protobuf.Empty":
		return map[string]any{"type": "object", "additionalProperties": false}, true
	case "google.protobuf.Any":
		return map[string]any{"type": "object", "properties": map[string]any{"@type": map[string]any{"type": "string"}}, "required": []string{"@type"}}, true
	case "google.protobuf.StringValue", "google.protobuf.BytesValue":
		return map[string]any{"type": "string"}, true
	case "google.protobuf.BoolValue":
		return map[string]any{"type": "boolean"}, true
	case "google.protobuf.Int32Value", "google.protobuf.UInt32Value":
		return map[string]any{"type": "integer"}, true
	case "google.protobuf.Int64Value", "google.protobuf.UInt64Value":
		return map[string]any{"type": []any{"integer", "string"}}, true
	case "google.protobuf.FloatValue", "google.protobuf.DoubleValue":
		return map[string]any{"type": "number"}, true
	}
	return nil, false
}
