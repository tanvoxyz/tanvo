// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
)

// CellEpochHeader carries the placement epoch to the cell, which refuses
// a request whose epoch is not the organization's and answers its own in
// the same header on every refusal (cloud §7.3).
const CellEpochHeader = "X-Tanvo-Cell-Epoch"

// Reasons of the router's errors, in the ErrorInfo of domain tanvo.xyz.
const (
	// ReasonWrongRegion: the organization lives in another region, whose
	// endpoint the metadata endpoint names; the request is not forwarded.
	ReasonWrongRegion = "wrong_region"
	// ReasonUnknownOrganization: no organization has the ID the request
	// names.
	ReasonUnknownOrganization = "unknown_organization"
	// ReasonRateLimited: the organization is over its request rate; retry
	// after Retry-After.
	ReasonRateLimited = "rate_limited"
	// ReasonBodyTooLarge: the request body is over the organization's
	// limit.
	ReasonBodyTooLarge = "body_too_large"
	// ReasonOrganizationMoving: the organization's cell has handed it over
	// at a later epoch than the directory knows yet, during a move's
	// switch; retry after Retry-After.
	ReasonOrganizationMoving = "organization_moving"
)

// errMoving reports a cell ahead of the directory; the proxy's error
// handler answers it.
var errMoving = errors.New("router: the cell is ahead of the directory")

const errorDomain = "tanvo.xyz"

// DefaultReplayLimit is the largest request body the router keeps to
// resend after a move.
const DefaultReplayLimit = 1 << 20

// Config configures a [Router].
type Config struct {
	// Region is the router's region code.
	Region string
	// Directory holds the region's organizations.
	Directory *Directory
	// Identity is the URL of identity, which serves the requests naming no
	// organization.
	Identity *url.URL
	// Limiter takes the requests' tokens; nil applies no rate limit.
	Limiter Limiter
	// Defaults are the limits of the organizations whose plan sets none.
	Defaults Limits
	// Transport reaches the cells and identity; [NewTransport] when nil.
	Transport http.RoundTripper
	// ReplayLimit is the largest body kept to resend a request after a
	// move; [DefaultReplayLimit] when zero, none when negative.
	ReplayLimit int64
	// Log logs the router's faults; nil discards.
	Log *slog.Logger
}

// Router is the regional router, an [http.Handler].
type Router struct {
	cfg    Config
	proxy  *httputil.ReverseProxy
	errors *connecthttp.ErrorWriter
}

// NewTransport returns the transport to the cells: HTTP/2 without TLS
// (h2c) to http URLs, which proxies gRPC streams, and HTTP/2 over TLS to
// https URLs.
func NewTransport() *http.Transport {
	t, _ := http.DefaultTransport.(*http.Transport)
	t = t.Clone()
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	p.SetHTTP2(true)
	t.Protocols = p
	return t
}

// New returns the router of cfg.
func New(cfg Config) *Router {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Transport == nil {
		cfg.Transport = NewTransport()
	}
	if cfg.ReplayLimit == 0 {
		cfg.ReplayLimit = DefaultReplayLimit
	}
	rt := &Router{cfg: cfg, errors: connecthttp.NewErrorWriter()}
	rt.proxy = &httputil.ReverseProxy{
		Rewrite:       rewrite,
		Transport:     &following{rt: rt},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			if errors.Is(err, errMoving) {
				w.Header().Set("Retry-After", "1")
				rt.fail(w, r, withReason(connect.CodeUnavailable, ReasonOrganizationMoving, "the organization is moving between cells; retry shortly"))
				return
			}
			rt.cfg.Log.WarnContext(r.Context(), "router: forwarding failed", "error", err)
			rt.fail(w, r, connect.NewError(connect.CodeUnavailable, "the organization's cell is unreachable"))
		},
	}
	return rt
}

// target is where a request goes: its entry, or identity when it names no
// organization.
type target struct {
	entry    Entry
	identity *url.URL
}

type targetKey struct{}

func rewrite(pr *httputil.ProxyRequest) {
	t, _ := pr.In.Context().Value(targetKey{}).(*target)
	u := t.identity
	if u == nil {
		u, _ = url.Parse(t.entry.CellURL)
	}
	pr.SetURL(u)
	pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
	pr.SetXForwarded()
	pr.Out.Host = pr.In.Host
	if t.identity == nil {
		pr.Out.Header.Set(CellEpochHeader, strconv.FormatInt(t.entry.Epoch, 10))
	}
}

// ServeHTTP routes r.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Header.Del(CellEpochHeader)
	org, ok := OrganizationOf(r)
	if !ok {
		if rt.cfg.Identity == nil {
			rt.fail(w, r, connect.NewError(connect.CodeNotFound, "no organization named"))
			return
		}
		rt.proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), targetKey{}, &target{identity: rt.cfg.Identity})))
		return
	}
	if !rt.cfg.Directory.Loaded() {
		rt.fail(w, r, connect.NewError(connect.CodeUnavailable, errNotLoaded.Error()))
		return
	}
	e, found, err := rt.cfg.Directory.Get(r.Context(), org)
	switch {
	case err != nil:
		rt.cfg.Log.WarnContext(r.Context(), "router: directory lookup failed", "organization", org, "error", err)
		rt.fail(w, r, connect.NewError(connect.CodeUnavailable, "the directory is unavailable"))
		return
	case !found:
		rt.fail(w, r, withReason(connect.CodeNotFound, ReasonUnknownOrganization, "no organization has this ID"))
		return
	case e.Region != rt.cfg.Region:
		endpoint := rt.cfg.Directory.Endpoint(e.Region)
		rt.fail(w, r, withReason(connect.CodeFailedPrecondition, ReasonWrongRegion,
			fmt.Sprintf("the organization lives in region %s; send its requests to %s", e.Region, endpoint),
			"region", e.Region, "endpoint", endpoint))
		return
	}
	limits := e.Limits.or(rt.cfg.Defaults)
	if limits.MaxBodyBytes > 0 {
		if r.ContentLength > limits.MaxBodyBytes {
			rt.fail(w, r, withReason(connect.CodeResourceExhausted, ReasonBodyTooLarge,
				fmt.Sprintf("the request body is over the organization's limit of %d bytes", limits.MaxBodyBytes)))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limits.MaxBodyBytes)
	}
	if rt.cfg.Limiter != nil && limits.RequestsPerSecond > 0 {
		ok, wait, err := rt.cfg.Limiter.Allow(r.Context(), org, limits.RequestsPerSecond, burstOf(limits.RequestsPerSecond, limits.Burst))
		switch {
		case err != nil:
			// A limiter down lets the requests through: the router keeps
			// routing without its dependencies.
			rt.cfg.Log.WarnContext(r.Context(), "router: rate limiter failed", "organization", org, "error", err)
		case !ok:
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
			rt.fail(w, r, withReason(connect.CodeResourceExhausted, ReasonRateLimited, "the organization is over its request rate; retry later"))
			return
		}
	}
	if rt.cfg.ReplayLimit > 0 && r.ContentLength > 0 && r.ContentLength <= rt.cfg.ReplayLimit {
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil {
			rt.fail(w, r, connect.NewError(connect.CodeInvalidArgument, "reading the request body failed"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	} else if r.ContentLength == 0 {
		r.GetBody = func() (io.ReadCloser, error) { return http.NoBody, nil }
	}
	rt.proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), targetKey{}, &target{entry: e})))
}

// fail answers err in the request's protocol.
func (rt *Router) fail(w http.ResponseWriter, r *http.Request, err error) {
	if werr := rt.errors.Write(w, r, err); werr != nil {
		rt.cfg.Log.DebugContext(r.Context(), "router: writing an error failed", "error", werr)
	}
}

// following sends a request to its cell and follows a move: when the cell
// refuses it with an epoch (the organization moved, or the router's entry
// is stale) and the control plane has a later placement, it updates the
// directory and resends the request there, once, when the body allows.
// When the cell's epoch is past the control plane's, the request is
// answered Unavailable, organization_moving, to be retried.
type following struct {
	rt *Router
}

func (f *following) RoundTrip(req *http.Request) (*http.Response, error) {
	base := f.rt.cfg.Transport
	t, _ := req.Context().Value(targetKey{}).(*target)
	res, err := base.RoundTrip(req)
	if err != nil || t == nil || t.identity != nil || res.Header.Get(CellEpochHeader) == "" {
		return res, err
	}
	fresh, found, lerr := f.rt.cfg.Directory.Refresh(req.Context(), t.entry.Organization)
	if lerr == nil && found && fresh.Epoch <= t.entry.Epoch {
		// The cell is past the directory's epoch: a move has switched and
		// the control plane has not recorded it yet, which takes moments.
		if cell, err := strconv.ParseInt(res.Header.Get(CellEpochHeader), 10, 64); err == nil && cell > fresh.Epoch {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
			_ = res.Body.Close()
			return nil, errMoving
		}
	}
	if lerr != nil || !found || fresh.Region != f.rt.cfg.Region || fresh.Epoch <= t.entry.Epoch || req.GetBody == nil {
		return res, nil
	}
	body, err := req.GetBody()
	if err != nil {
		return res, nil
	}
	u, err := url.Parse(fresh.CellURL)
	if err != nil {
		return res, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	again := req.Clone(req.Context())
	again.Body = body
	again.URL.Scheme, again.URL.Host = u.Scheme, u.Host
	again.URL.Path = joinPath(u.Path, req.URL.Path, t.entry.CellURL)
	again.Header.Set(CellEpochHeader, strconv.FormatInt(fresh.Epoch, 10))
	f.rt.cfg.Log.InfoContext(req.Context(), "router: following a move", "organization", fresh.Organization,
		"from", t.entry.Cell, "to", fresh.Cell, "epoch", fresh.Epoch)
	return base.RoundTrip(again)
}

// joinPath replaces the old cell URL's path prefix of p with prefix.
func joinPath(prefix, p, oldURL string) string {
	if u, err := url.Parse(oldURL); err == nil && u.Path != "" && u.Path != "/" {
		if len(p) >= len(u.Path) && p[:len(u.Path)] == u.Path {
			p = p[len(u.Path):]
		}
	}
	if prefix == "" || prefix == "/" {
		return p
	}
	return prefix + p
}

// withReason returns a Connect error with an ErrorInfo of reason and
// metadata md (key, value pairs).
func withReason(code connect.Code, reason, msg string, md ...string) *connect.Error {
	e := connect.NewError(code, msg)
	info := &errdetails.ErrorInfo{Reason: reason, Domain: errorDomain}
	if len(md) > 0 {
		info.Metadata = map[string]string{}
		for i := 0; i+1 < len(md); i += 2 {
			info.Metadata[md[i]] = md[i+1]
		}
	}
	if d, err := connectproto.NewErrorDetail(info); err == nil {
		e = e.WithDetail(d)
	}
	return e
}

// Ready answers 200 once the directory is loaded, for readiness probes.
func (rt *Router) Ready(w http.ResponseWriter, _ *http.Request) {
	if !rt.cfg.Directory.Loaded() {
		http.Error(w, errNotLoaded.Error(), http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
