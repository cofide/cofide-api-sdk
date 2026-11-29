// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

// Package fieldbehavior applies the google.api.field_behavior annotations of the new APIs to messages, so that fake
// Connect handlers follow the API definitions without restating them.
//
// The annotations are read from the message descriptors at run time, so a field gains or loses a behaviour without
// any change to the fakes. Errors are gRPC status errors, like the rest of the fake Connect.
package fieldbehavior

import (
	"slices"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Has reports whether a field is annotated with a behaviour.
func Has(field protoreflect.FieldDescriptor, behavior annotations.FieldBehavior) bool {
	behaviors, _ := proto.GetExtension(field.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	return slices.Contains(behaviors, behavior)
}

// Updatable reports whether an update can change a field, which it can unless the field is OUTPUT_ONLY or IMMUTABLE.
func Updatable(field protoreflect.FieldDescriptor) bool {
	return !Has(field, annotations.FieldBehavior_OUTPUT_ONLY) && !Has(field, annotations.FieldBehavior_IMMUTABLE)
}

// CheckRequired returns an InvalidArgument error naming the first REQUIRED field of msg that is not set. A scalar
// field is set if it is not its zero value.
//
// It checks only the fields of msg itself, not of messages within it, since what an operation requires of a nested
// resource depends on the operation: an update need not repeat the resource's immutable required fields. Check a
// request, then the resource it holds once any update is applied.
func CheckRequired(msg proto.Message) error {
	m := msg.ProtoReflect()
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		field := fields.Get(i)
		if Has(field, annotations.FieldBehavior_REQUIRED) && !m.Has(field) {
			return status.Errorf(codes.InvalidArgument, "%s is required", field.Name())
		}
	}
	return nil
}

// ClearOutputOnly clears the OUTPUT_ONLY fields of msg, which a server sets, so that any values a client sent for them
// are ignored.
func ClearOutputOnly(msg proto.Message) {
	m := msg.ProtoReflect()
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		if field := fields.Get(i); Has(field, annotations.FieldBehavior_OUTPUT_ONLY) {
			m.Clear(field)
		}
	}
}

// ApplyUpdate copies fields of update onto stored, and reports whether the update selected any.
//
// mask is a Cofide update mask message, with a bool field for each field of the resource that it can select. A nil
// mask selects every updatable field, for a full replacement. Otherwise the fields set to true are copied, so a mask
// with none set to true changes nothing, and selecting a field that is not updatable is an InvalidArgument error.
func ApplyUpdate(stored, update, mask proto.Message) (bool, error) {
	s, u := stored.ProtoReflect(), update.ProtoReflect()
	fields := s.Descriptor().Fields()

	if mask == nil || !mask.ProtoReflect().IsValid() {
		for i := range fields.Len() {
			if field := fields.Get(i); Updatable(field) {
				copyField(s, u, field)
			}
		}
		return true, nil
	}

	m := mask.ProtoReflect()
	maskFields := m.Descriptor().Fields()
	selected := false
	for i := range maskFields.Len() {
		maskField := maskFields.Get(i)
		if maskField.Kind() != protoreflect.BoolKind || !m.Get(maskField).Bool() {
			continue
		}
		field := fields.ByName(maskField.Name())
		if field == nil {
			return false, status.Errorf(codes.Internal, "update mask field %s has no matching field in %s", maskField.Name(), s.Descriptor().FullName())
		}
		if !Updatable(field) {
			return false, status.Errorf(codes.InvalidArgument, "%s cannot be updated", field.Name())
		}
		copyField(s, u, field)
		selected = true
	}
	return selected, nil
}

func copyField(dst, src protoreflect.Message, field protoreflect.FieldDescriptor) {
	if src.Has(field) {
		dst.Set(field, src.Get(field))
	} else {
		dst.Clear(field)
	}
}
