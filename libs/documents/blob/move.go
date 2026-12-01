package blob

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// Mover is a blob store whose objects of an organization can be listed,
// stored under their references and deleted, so that an organization's
// move (cloud §7.4) copies them to another store keeping the references
// its rows hold. [Local] and [S3] implement it.
type Mover interface {
	// List returns the references of org's objects.
	List(ctx context.Context, org core.OrganizationID) ([]core.BlobRef, error)
	// Open opens the object ref of org and returns its media type.
	Open(ctx context.Context, org core.OrganizationID, ref core.BlobRef) (io.ReadCloser, string, error)
	// PutAt stores body as the object ref of org, replacing it.
	PutAt(ctx context.Context, org core.OrganizationID, ref core.BlobRef, contentType string, body io.Reader) error
	// Delete deletes the object ref of org.
	Delete(ctx context.Context, org core.OrganizationID, ref core.BlobRef) error
}

var (
	_ Mover = (*Local)(nil)
	_ Mover = (*S3)(nil)
)

// CopyOrganization copies every object of org from src to dst under the
// same reference and returns the number copied; copying again overwrites
// them with the same content.
func CopyOrganization(ctx context.Context, src, dst Mover, org core.OrganizationID) (int, error) {
	refs, err := src.List(ctx, org)
	if err != nil {
		return 0, err
	}
	for i, ref := range refs {
		body, ct, err := src.Open(ctx, org, ref)
		if err != nil {
			return i, err
		}
		err = dst.PutAt(ctx, org, ref, ct, body)
		_ = body.Close()
		if err != nil {
			return i, err
		}
	}
	return len(refs), nil
}

// DeleteOrganization deletes every object of org from m, after the
// organization moved out and its retention elapsed.
func DeleteOrganization(ctx context.Context, m Mover, org core.OrganizationID) (int, error) {
	refs, err := m.List(ctx, org)
	if err != nil {
		return 0, err
	}
	for i, ref := range refs {
		if err := m.Delete(ctx, org, ref); err != nil {
			return i, err
		}
	}
	return len(refs), nil
}

// List implements [Mover].
func (l *Local) List(_ context.Context, org core.OrganizationID) ([]core.BlobRef, error) {
	if err := checkOrg(org); err != nil {
		return nil, err
	}
	dirs, err := fs.ReadDir(l.root.FS(), org.String())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("blob: list: %w", err)
	}
	var out []core.BlobRef
	for _, d := range dirs {
		if !d.IsDir() || !isRandom(d.Name()) {
			continue
		}
		files, err := fs.ReadDir(l.root.FS(), org.String()+"/"+d.Name())
		if err != nil {
			return nil, fmt.Errorf("blob: list: %w", err)
		}
		for _, f := range files {
			if f.Type().IsRegular() && isName(f.Name()) {
				out = append(out, core.BlobRef(d.Name()+"/"+f.Name()))
			}
		}
	}
	return out, nil
}

// Open implements [Mover].
func (l *Local) Open(_ context.Context, org core.OrganizationID, ref core.BlobRef) (io.ReadCloser, string, error) {
	f, ct, err := l.open(org, ref)
	if err != nil {
		return nil, "", err
	}
	return f, ct, nil
}

// PutAt implements [Mover].
func (l *Local) PutAt(ctx context.Context, org core.OrganizationID, ref core.BlobRef, contentType string, body io.Reader) error {
	if err := checkOrg(org); err != nil {
		return err
	}
	contentType, err := normalizeContentType(contentType)
	if err != nil {
		return err
	}
	return l.putAt(ctx, org, ref, contentType, body)
}

// List implements [Mover] with ListObjectsV2 under the organization's
// prefix.
func (s *S3) List(ctx context.Context, org core.OrganizationID) ([]core.BlobRef, error) {
	if err := checkOrg(org); err != nil {
		return nil, err
	}
	prefix := s.prefix + org.String() + "/"
	var out []core.BlobRef
	token := ""
	for {
		u := s.objectURL("")
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("blob: build S3 request: %w", err)
		}
		s.signer.sign(req, hexSHA256(nil), s.clock.Now())
		resp, err := s.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("blob: S3 list: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			err := readS3Error(resp)
			drain(resp)
			return nil, fmt.Errorf("blob: list: %w", err)
		}
		var doc struct {
			Contents []struct {
				Key string `xml:"Key"`
			} `xml:"Contents"`
			IsTruncated           bool   `xml:"IsTruncated"`
			NextContinuationToken string `xml:"NextContinuationToken"`
		}
		err = xml.NewDecoder(resp.Body).Decode(&doc)
		drain(resp)
		if err != nil {
			return nil, fmt.Errorf("blob: list: %w", err)
		}
		for _, c := range doc.Contents {
			ref := core.BlobRef(strings.TrimPrefix(c.Key, prefix))
			if _, _, err := checkRef(ref); err == nil {
				out = append(out, ref)
			}
		}
		if !doc.IsTruncated || doc.NextContinuationToken == "" {
			return out, nil
		}
		token = doc.NextContinuationToken
	}
}

// Open implements [Mover] with GetObject.
func (s *S3) Open(ctx context.Context, org core.OrganizationID, ref core.BlobRef) (io.ReadCloser, string, error) {
	key, err := s.key(org, ref)
	if err != nil {
		return nil, "", err
	}
	resp, err := s.do(ctx, http.MethodGet, key, nil, nil)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, resp.Header.Get("Content-Type"), nil
	}
	defer drain(resp)
	if err := readS3Error(resp); !isNoSuchKey(err) {
		return nil, "", fmt.Errorf("blob: get %q: %w", ref, err)
	}
	return nil, "", fmt.Errorf("blob: %q: %w", ref, core.ErrNotFound)
}

// PutAt implements [Mover] with PutObject.
func (s *S3) PutAt(ctx context.Context, org core.OrganizationID, ref core.BlobRef, contentType string, body io.Reader) error {
	if err := checkOrg(org); err != nil {
		return err
	}
	contentType, err := normalizeContentType(contentType)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, io.LimitReader(body, s.maxPut+1)); err != nil {
		return fmt.Errorf("blob: read body: %w", err)
	}
	if int64(buf.Len()) > s.maxPut {
		return fmt.Errorf("blob: %w: object larger than %d bytes", core.ErrInvalidValue, s.maxPut)
	}
	return s.putAt(ctx, org, ref, contentType, buf.Bytes())
}
