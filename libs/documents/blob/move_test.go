package blob

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// TestCopyOrganization copies an organization's objects from a local
// store to S3 and back to another local store: the references and media
// types are kept, another organization's objects stay, and deleting
// removes the copies.
func TestCopyOrganization(t *testing.T) {
	ctx := t.Context()
	src, _, _ := newTestLocal(t)
	s3, _, _ := newTestS3(t, "", nil)
	dst, _, _ := newTestLocal(t)
	ids := core.UUIDv7Generator{}
	org, other := core.NewID[core.OrganizationID](ids), core.NewID[core.OrganizationID](ids)
	var refs []core.BlobRef
	for i, name := range []string{"invoice.pdf", "logo.png", "export.csv"} {
		ref, err := src.Put(ctx, org, name, []string{"application/pdf", "image/png", "text/csv"}[i], strings.NewReader("body of "+name))
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ref)
	}
	if _, err := src.Put(ctx, other, "other.pdf", "application/pdf", strings.NewReader("other")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		from, to Mover
	}{
		{"local to S3", src, s3},
		{"S3 to local", s3, dst},
	} {
		n, err := CopyOrganization(ctx, tt.from, tt.to, org)
		if err != nil || n != 3 {
			t.Fatalf("%s: CopyOrganization() got = %d, %v, want = 3, nil", tt.name, n, err)
		}
		got, err := tt.to.List(ctx, org)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		want := slices.Sorted(slices.Values(refs))
		if !slices.Equal(got, want) {
			t.Errorf("%s: List() got = %v, want = %v", tt.name, got, want)
		}
		body, ct, err := tt.to.Open(ctx, org, refs[1])
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(body)
		_ = body.Close()
		if string(b) != "body of logo.png" || ct != "image/png" {
			t.Errorf("%s: Open() got = %q, %q, want = body of logo.png, image/png", tt.name, b, ct)
		}
		if got, _ := tt.to.List(ctx, other); len(got) != 0 {
			t.Errorf("%s: other organization's objects got = %v, want = none", tt.name, got)
		}
	}
	if n, err := DeleteOrganization(ctx, s3, org); err != nil || n != 3 {
		t.Errorf("DeleteOrganization() got = %d, %v, want = 3, nil", n, err)
	}
	if got, err := s3.List(ctx, org); err != nil || len(got) != 0 {
		t.Errorf("List() after the deletion got = %v, %v, want = none", got, err)
	}
}
