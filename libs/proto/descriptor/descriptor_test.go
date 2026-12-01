// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Apache-2.0

package descriptor_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/alert/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/analytics/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/attribution/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/catalog/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/common/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/coupon/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/creditnote/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/customer/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/dataapi/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/dunning/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/event/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/export/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/integration/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/invoice/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/log/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/organization/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/payment/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/portal/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/quote/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/subscription/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/tax/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/usage/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/wallet/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/webhook/v1"
	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1"
)

// TestSetMatchesGeneratedCode checks that the embedded set describes the
// same API as the generated Go code: run `pnpm nx run proto:generate`
// when it fails.
func TestSetMatchesGeneratedCode(t *testing.T) {
	set, err := descriptor.Set()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range set.GetFile() {
		if !strings.HasPrefix(f.GetName(), "tanvo/") {
			continue
		}
		seen[f.GetName()] = true
		fd, err := protoregistry.GlobalFiles.FindFileByPath(f.GetName())
		if err != nil {
			t.Errorf("file %s: got = not generated, want = generated", f.GetName())
			continue
		}
		// The file options differ, as buf generate sets the managed ones,
		// and buf build adds its module (an unknown field).
		got, want := proto.CloneOf(f), protodesc.ToFileDescriptorProto(fd)
		got.SourceCodeInfo, got.Options, want.Options = nil, nil, nil
		got.ProtoReflect().SetUnknown(nil)
		if !proto.Equal(got, want) {
			t.Errorf("file %s: got = a set that differs from the generated code, want = the same descriptor", f.GetName())
		}
		if f.GetSourceCodeInfo() == nil {
			t.Errorf("file %s: got = no source info, want = the doc comments", f.GetName())
		}
	}
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if p := fd.Path(); strings.HasPrefix(p, "tanvo/") && !seen[p] {
			t.Errorf("file %s: got = missing from the set, want = present", p)
		}
		return true
	})
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	if files.NumFiles() != len(set.GetFile()) {
		t.Errorf("Files() got = %d files, want = %d", files.NumFiles(), len(set.GetFile()))
	}
}
