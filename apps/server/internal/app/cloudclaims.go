package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// ReasonClaimConflict is the reason of the control plane's refusal of a
// key another owner holds.
const ReasonClaimConflict = "claim_conflict"

// cloudClaimsTimeout bounds one call to the control plane.
const cloudClaimsTimeout = 10 * time.Second

// maxClaimsPerCall is the most claims ClaimsService takes in one call.
const maxClaimsPerCall = 100

// cloudClaims makes the global claims of a Tanvo Cloud cell through the
// control plane's ClaimsService (cloud §3).
type cloudClaims struct {
	client cloudv1connect.ClaimsServiceClient
}

var _ port.GlobalClaims = cloudClaims{}

// newCloudClaims returns the claims of the control plane at url,
// authenticated with token.
func newCloudClaims(url, token string, base http.RoundTripper) cloudClaims {
	if base == nil {
		base = http.DefaultTransport
	}
	hc := &http.Client{Timeout: cloudClaimsTimeout, Transport: bearerTransport{token: token, next: base}}
	return cloudClaims{client: cloudv1connect.NewClaimsServiceClient(connect.NewClient(connecthttp.NewTransport(hc, url)))}
}

func claimsProto(claims []port.GlobalClaim) []*cloudv1.GlobalClaim {
	out := make([]*cloudv1.GlobalClaim, len(claims))
	for i, c := range claims {
		out[i] = cloudv1.GlobalClaim_builder{Kind: new(string(c.Kind)), Key: new(c.Key), Owner: new(c.Owner)}.Build()
	}
	return out
}

// Claim implements [port.GlobalClaims], in batches the service accepts;
// a batch refused leaves the earlier ones claimed, which their owner may
// claim again.
func (c cloudClaims) Claim(ctx context.Context, claims ...port.GlobalClaim) error {
	for batch := range slices.Chunk(claims, maxClaimsPerCall) {
		_, err := c.client.Claim(ctx, cloudv1.ClaimRequest_builder{Claims: claimsProto(batch)}.Build())
		if rpc.ErrorReason(err) == ReasonClaimConflict {
			return port.ClaimConflict(batch[0])
		}
		if err != nil {
			return fmt.Errorf("cloud claims: claim: %w", err)
		}
	}
	return nil
}

// Release implements [port.GlobalClaims].
func (c cloudClaims) Release(ctx context.Context, claims ...port.GlobalClaim) error {
	for batch := range slices.Chunk(claims, maxClaimsPerCall) {
		if _, err := c.client.Release(ctx, cloudv1.ReleaseRequest_builder{Claims: claimsProto(batch)}.Build()); err != nil {
			return fmt.Errorf("cloud claims: release: %w", err)
		}
	}
	return nil
}

// bearerTransport sends a bearer token with every request.
type bearerTransport struct {
	token string
	next  http.RoundTripper
}

// RoundTrip implements [http.RoundTripper].
func (t bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.next.RoundTrip(r)
}
