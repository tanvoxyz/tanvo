package x402pay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// Connection security log events (lago Utils::SecurityLog, log_type
// "integration", integration_type "x402").
const (
	// SecurityLogType is the log type of the connection events.
	SecurityLogType = "integration"
	// EventConnectionCreated: a connection was created.
	EventConnectionCreated = "integration.created"
	// EventConnectionUpdated: a connection was updated; the resources
	// also hold each changed attribute as {deleted, added}.
	EventConnectionUpdated = "integration.updated"
	// EventConnectionDeleted: a connection was deleted.
	EventConnectionDeleted = "integration.deleted"
)

// FieldCDPAPIKey is the field of a refusal of the CDP API key.
const FieldCDPAPIKey = "cdp_api_key"

// SecurityLogger records the connection security logs; apps/server adapts
// the security log store. It has the method of the integrations'
// logger, so one adapter serves both.
type SecurityLogger interface {
	// RecordIntegration records event of org with resources.
	RecordIntegration(ctx context.Context, org core.OrganizationID, event string, resources map[string]any) error
}

// WithSecurityLog makes s record the connection security logs through l
// in the transaction of each change, and returns s.
func (s *Service) WithSecurityLog(l SecurityLogger) *Service {
	s.seclog = l
	return s
}

// ConnectionInput is a new connection.
type ConnectionInput struct {
	// Code identifies the connection in the organization.
	Code string
	// Name names it.
	Name string
	// Facilitator is the facilitator; coinbase_cdp when empty.
	Facilitator x402.FacilitatorKind
	// Asset is the token; usdc when empty.
	Asset x402.AssetCode
	// Networks are the networks it settles on.
	Networks []x402.Network
	// PayoutAddresses are the payout addresses of each network family.
	PayoutAddresses map[x402.Family]string
	// AutoCreateCustomers lets strangers pay; true when nil.
	AutoCreateCustomers *bool
	// AllowedOrigins are the web origins of the resources it charges for.
	AllowedOrigins []string
	// Credentials are the facilitator credentials, sealed at rest.
	Credentials x402.Credentials
}

// ConnectionUpdate changes a connection; unset fields are kept, and the
// networks, payout addresses and origins are replaced as wholes.
type ConnectionUpdate struct {
	// Code and Name rename the connection.
	Code, Name core.Optional[string]
	// Networks are the networks it settles on.
	Networks core.Optional[[]x402.Network]
	// PayoutAddresses are the payout addresses of each family.
	PayoutAddresses core.Optional[map[x402.Family]string]
	// AutoCreateCustomers lets strangers pay.
	AutoCreateCustomers core.Optional[bool]
	// AllowedOrigins are the web origins of the resources it charges for.
	AllowedOrigins core.Optional[[]string]
	// APIKeyID and APIKeySecret replace one credential each.
	APIKeyID, APIKeySecret core.Optional[string]
}

// CreateConnection creates a connection of org after checking it with
// its facilitator: the facilitator supports every network, and each
// payout address is an account of the credentials' project. A code held
// by a live connection is code: value_already_exist; a facilitator that
// cannot answer is a *ThirdPartyError.
//
// source: app/services/x402/connections/create_service.rb
func (s *Service) CreateConnection(ctx context.Context, org core.OrganizationID, in ConnectionInput) (*x402.Connection, error) {
	if s.box == nil {
		return nil, ErrNoFacilitator
	}
	now := s.d.Clock.Now().UTC()
	c := &x402.Connection{
		ID: core.NewID[core.X402ConnectionID](s.d.IDs), OrganizationID: org, Code: in.Code, Name: in.Name,
		Facilitator: in.Facilitator, Asset: in.Asset, Networks: slices.Clone(in.Networks),
		PayoutAddresses: maps.Clone(in.PayoutAddresses), AllowedOrigins: slices.Clone(in.AllowedOrigins),
		AutoCreateCustomers: in.AutoCreateCustomers == nil || *in.AutoCreateCustomers, CreatedAt: now, UpdatedAt: now,
	}
	if c.Facilitator == "" {
		c.Facilitator = x402.FacilitatorCoinbaseCDP
	}
	if c.Asset == "" {
		c.Asset = x402.AssetUSDC
	}
	if c.AllowedOrigins == nil {
		c.AllowedOrigins = []string{}
	}
	env, err := s.environment(ctx, org)
	if err != nil {
		return nil, err
	}
	if err := s.seal(ctx, c, in.Credentials, nil); err != nil {
		return nil, err
	}
	if err := s.validateConnection(ctx, c, in.Credentials, env, nil); err != nil {
		return nil, err
	}
	if err := s.verifyConnection(ctx, c, in.Credentials); err != nil {
		return nil, err
	}
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := codeFree(ctx, r, c); err != nil {
			return err
		}
		if err := r.X402Connections.Create(ctx, c); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return fieldError("code", core.CodeAlreadyExists)
			}
			return fmt.Errorf("create x402 connection: %w", err)
		}
		return s.recordConnection(ctx, c, EventConnectionCreated, nil)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// GetConnection returns the live connection code of org; a missing or
// deleted one is a *core.NotFoundError of x402_connection.
func (s *Service) GetConnection(ctx context.Context, org core.OrganizationID, code string) (*x402.Connection, error) {
	var c *x402.Connection
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		c, err = liveConnection(ctx, r, org, code)
		return err
	})
	return c, err
}

// GetConnectionByID returns the live connection id of org; a missing or
// deleted one is a *core.NotFoundError of x402_connection.
func (s *Service) GetConnectionByID(ctx context.Context, org core.OrganizationID, id core.X402ConnectionID) (*x402.Connection, error) {
	var c *x402.Connection
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		c, err = r.X402Connections.Get(ctx, org, id)
		switch {
		case errors.Is(err, core.ErrNotFound), err == nil && c.DeletedAt != nil:
			return core.NotFound("x402_connection")
		case err != nil:
			return fmt.Errorf("get x402 connection %s: %w", id, err)
		}
		return nil
	})
	return c, err
}

// ListConnections returns a page of the live connections of org, newest
// first, then by id.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (index)
func (s *Service) ListConnections(ctx context.Context, org core.OrganizationID, page core.PageRequest) (core.Page[*x402.Connection], error) {
	var out core.Page[*x402.Connection]
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		out, err = r.X402Connections.List(ctx, org, page)
		return err
	})
	return out, err
}

// UpdateConnection changes the live connection code of org. A change of
// the networks, payout addresses or credentials is checked with the
// facilitator first, outside the row lock; under the lock, a connection
// deleted meanwhile is not found, and one whose checked values another
// update changed meanwhile is base: changed_concurrently.
//
// source: app/services/x402/connections/update_service.rb
func (s *Service) UpdateConnection(ctx context.Context, org core.OrganizationID, code string, u ConnectionUpdate) (*x402.Connection, error) {
	if s.box == nil {
		return nil, ErrNoFacilitator
	}
	cur, err := s.GetConnection(ctx, org, code)
	if err != nil {
		return nil, err
	}
	env, err := s.environment(ctx, org)
	if err != nil {
		return nil, err
	}
	next, creds, err := s.applyUpdate(ctx, cur, u)
	if err != nil {
		return nil, err
	}
	if err := s.validateConnection(ctx, next, creds, env, cur.Networks); err != nil {
		return nil, err
	}
	curCreds, err := s.credentials(ctx, cur)
	if err != nil {
		return nil, err
	}
	check := !sameLiveCheck(cur, curCreds, next, creds)
	if check {
		if err := s.verifyConnection(ctx, next, creds); err != nil {
			return nil, err
		}
	}
	var out *x402.Connection
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		locked, err := r.X402Connections.Lock(ctx, org, cur.ID)
		if err != nil {
			return fmt.Errorf("lock x402 connection: %w", err)
		}
		if locked.DeletedAt != nil {
			return core.NotFound("x402_connection")
		}
		// Apply the update afresh to the locked row: another update may
		// have changed what it does not send.
		again, againCreds, err := s.applyUpdate(ctx, locked, u)
		if err != nil {
			return err
		}
		if err := s.validateConnection(ctx, again, againCreds, env, locked.Networks); err != nil {
			return err
		}
		lockedCreds, err := s.credentials(ctx, locked)
		if err != nil {
			return err
		}
		// What the facilitator checked must be what is saved: refuse a
		// change of the checked values unless they are the ones checked.
		if !sameLiveCheck(locked, lockedCreds, again, againCreds) &&
			(!check || !sameLiveCheck(again, againCreds, next, creds)) {
			return refusal(x402.CodeChangedConcurrently)
		}
		if again.Code != locked.Code {
			if err := codeFree(ctx, r, again); err != nil {
				return err
			}
		}
		again.UpdatedAt = s.d.Clock.Now().UTC()
		if err := r.X402Connections.Update(ctx, again); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return fieldError("code", core.CodeAlreadyExists)
			}
			return fmt.Errorf("update x402 connection: %w", err)
		}
		out = again
		return s.recordConnection(ctx, again, EventConnectionUpdated, connectionDiff(locked, again))
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DeleteConnection deletes the live connection code of org, keeping its
// row for the settlements that reference it.
//
// source: app/services/x402/connections/destroy_service.rb
func (s *Service) DeleteConnection(ctx context.Context, org core.OrganizationID, code string) (*x402.Connection, error) {
	var c *x402.Connection
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		live, err := liveConnection(ctx, r, org, code)
		if err != nil {
			return err
		}
		if c, err = r.X402Connections.Lock(ctx, org, live.ID); err != nil {
			return fmt.Errorf("lock x402 connection: %w", err)
		}
		now := s.d.Clock.Now().UTC()
		c.DeletedAt, c.UpdatedAt = &now, now
		if err := r.X402Connections.Update(ctx, c); err != nil {
			return fmt.Errorf("delete x402 connection: %w", err)
		}
		return s.recordConnection(ctx, c, EventConnectionDeleted, nil)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// liveConnection reads the live connection code of org.
func liveConnection(ctx context.Context, r port.Repos, org core.OrganizationID, code string) (*x402.Connection, error) {
	c, err := r.X402Connections.GetByCode(ctx, org, code)
	if errors.Is(err, core.ErrNotFound) {
		return nil, core.NotFound("x402_connection")
	}
	if err != nil {
		return nil, fmt.Errorf("get x402 connection %q: %w", code, err)
	}
	return c, nil
}

// codeFree refuses the code of c when another live connection holds it.
func codeFree(ctx context.Context, r port.Repos, c *x402.Connection) error {
	other, err := r.X402Connections.GetByCode(ctx, c.OrganizationID, c.Code)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("get x402 connection %q: %w", c.Code, err)
	case other.ID != c.ID:
		return fieldError("code", core.CodeAlreadyExists)
	}
	return nil
}

// environment returns the x402 environment of org.
func (s *Service) environment(ctx context.Context, org core.OrganizationID) (x402.Environment, error) {
	var env x402.Environment
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, org)
		if err != nil {
			return fmt.Errorf("get organization: %w", err)
		}
		env = x402.EnvironmentOf(o.X402Mainnet)
		return nil
	})
	return env, err
}

// seal seals creds into c; old are the sealed bytes to keep when creds
// are not set (nil for a new connection).
func (s *Service) seal(ctx context.Context, c *x402.Connection, creds x402.Credentials, old []byte) error {
	if creds.Validate() != nil {
		c.Secrets = old
		if c.Secrets == nil {
			c.Secrets = []byte{0}
		}
		return nil
	}
	plain, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("encode x402 credentials: %w", err)
	}
	if c.Secrets, err = s.box.Seal(ctx, c.OrganizationID, plain); err != nil {
		return fmt.Errorf("seal x402 credentials: %w", err)
	}
	return nil
}

// validateConnection normalizes and validates c with its credentials;
// stored are the networks of the stored row (nil for a new connection).
func (s *Service) validateConnection(ctx context.Context, c *x402.Connection, creds x402.Credentials, env x402.Environment, stored []x402.Network) error {
	var v core.Validator
	v.Merge("", creds.Validate())
	c.Normalize()
	v.Merge("", c.Validate(env, stored))
	if err := v.Err(); err != nil {
		return err
	}
	if c.Code == "" {
		return nil
	}
	// Refuse a taken code before asking the facilitator (lago's
	// uniqueness validation runs with the others).
	return s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error { return codeFree(ctx, r, c) })
}

// credentials opens the credentials sealed in c.
func (s *Service) credentials(ctx context.Context, c *x402.Connection) (x402.Credentials, error) {
	var creds x402.Credentials
	plain, err := s.box.Open(ctx, c.OrganizationID, c.Secrets)
	if err != nil {
		return creds, fmt.Errorf("open x402 connection %s credentials: %w", c.ID, err)
	}
	if err := json.Unmarshal(plain, &creds); err != nil {
		return creds, fmt.Errorf("decode x402 connection %s credentials: %w", c.ID, err)
	}
	return creds, nil
}

// applyUpdate returns cur with u applied and the credentials it then has.
func (s *Service) applyUpdate(ctx context.Context, cur *x402.Connection, u ConnectionUpdate) (*x402.Connection, x402.Credentials, error) {
	next := *cur
	next.Networks = slices.Clone(cur.Networks)
	next.PayoutAddresses = maps.Clone(cur.PayoutAddresses)
	next.AllowedOrigins = slices.Clone(cur.AllowedOrigins)
	u.Code.Apply(&next.Code)
	u.Name.Apply(&next.Name)
	if u.Networks.Set {
		next.Networks = slices.Clone(u.Networks.Value)
	}
	if u.PayoutAddresses.Set {
		next.PayoutAddresses = maps.Clone(u.PayoutAddresses.Value)
	}
	if u.AllowedOrigins.Set {
		next.AllowedOrigins = slices.Clone(u.AllowedOrigins.Value)
	}
	if next.AllowedOrigins == nil {
		next.AllowedOrigins = []string{}
	}
	u.AutoCreateCustomers.Apply(&next.AutoCreateCustomers)
	creds, err := s.credentials(ctx, cur)
	if err != nil {
		return nil, creds, err
	}
	if !u.APIKeyID.Set && !u.APIKeySecret.Set {
		return &next, creds, nil
	}
	u.APIKeyID.Apply(&creds.APIKeyID)
	u.APIKeySecret.Apply(&creds.APIKeySecret)
	if err := s.seal(ctx, &next, creds, cur.Secrets); err != nil {
		return nil, creds, err
	}
	return &next, creds, nil
}

// sameLiveCheck reports whether a with credentials ac and b with bc hold
// the same values the facilitator checks: the networks, the payout
// addresses and the credentials.
//
// source: app/services/x402/connections/update_service.rb:13,71-77
func sameLiveCheck(a *x402.Connection, ac x402.Credentials, b *x402.Connection, bc x402.Credentials) bool {
	return slices.Equal(a.Networks, b.Networks) && maps.Equal(a.PayoutAddresses, b.PayoutAddresses) && ac == bc
}

// verifyConnection checks c with its facilitator.
//
// source: app/services/x402/connections/verify_service.rb
func (s *Service) verifyConnection(ctx context.Context, c *x402.Connection, creds x402.Credentials) error {
	if s.facilitators == nil {
		return ErrNoFacilitator
	}
	fac, err := s.facilitators.For(c.Facilitator, creds)
	if err != nil {
		return fmt.Errorf("x402 connection facilitator: %w", err)
	}
	supported, err := fac.Supported(ctx)
	if err != nil {
		return credentialRefusal(c, err)
	}
	for _, n := range c.Networks {
		if !supported.Supports(n) {
			return fieldError("networks", x402.CodeUnsupportedNetwork)
		}
	}
	return s.verifyPayouts(ctx, c, fac)
}

// credentialRefusal maps a failure of the supported call.
//
// source: app/services/x402/connections/verify_service.rb:20-28
func credentialRefusal(c *x402.Connection, err error) error {
	if errors.Is(err, x402.ErrInvalidKey) {
		return fieldError(FieldCDPAPIKey, x402.CodeInvalidCredentials)
	}
	if fe := (*x402.FacilitatorError)(nil); errors.As(err, &fe) && errors.Is(fe.Kind, x402.ErrFacilitatorCredentials) {
		if fe.HTTPStatus == 402 {
			return fieldError(FieldCDPAPIKey, x402.CodePaymentMethodRequired)
		}
		return fieldError(FieldCDPAPIKey, x402.CodeInvalidCredentials)
	}
	return thirdParty(c, err)
}

// verifyPayouts checks the payout address of each family in use is an
// account of the credentials' project.
//
// source: app/services/x402/connections/verify_payout_address_service.rb
func (s *Service) verifyPayouts(ctx context.Context, c *x402.Connection, fac x402.Facilitator) error {
	var v core.Validator
	for _, f := range c.Families() {
		l, err := fac.LookupAccount(ctx, f, c.PayoutAddresses[f])
		if err != nil {
			return credentialRefusal(c, err)
		}
		switch l.Outcome {
		case x402.AccountFound:
		case x402.AccountNotFound:
			v.Add(x402.PayoutField(f), x402.CodeNotInCDPProject)
		case x402.AccountInvalid:
			v.Add(x402.PayoutField(f), x402.CodeRejectedByCDP)
		case x402.AccountForbidden:
			return fieldError(FieldCDPAPIKey, x402.CodeMissingAccountReadPermission)
		default:
			reason := "unavailable_error"
			if l.Outcome == x402.AccountRateLimited {
				reason = "rate_limit_error"
			}
			answered := "nothing"
			if l.HTTPStatus != 0 {
				answered = strconv.Itoa(l.HTTPStatus)
			}
			return &ThirdPartyError{
				ThirdParty: c.Facilitator, Code: reason,
				Message: fmt.Sprintf("%s: %s account lookup answered %s", reason, f, answered),
			}
		}
	}
	return v.Err()
}

// recordConnection writes event for c with the changed attributes diff;
// a nil logger records nothing.
func (s *Service) recordConnection(ctx context.Context, c *x402.Connection, event string, diff map[string]any) error {
	if s.seclog == nil {
		return nil
	}
	res := map[string]any{"integration_name": c.Name, "integration_type": "x402"}
	maps.Copy(res, diff)
	if err := s.seclog.RecordIntegration(ctx, c.OrganizationID, event, res); err != nil {
		return fmt.Errorf("record %s: %w", event, err)
	}
	return nil
}

// connectionState returns the attributes of c an update log compares:
// lago's columns except updated_at and secrets.
func connectionState(c *x402.Connection) map[string]any {
	networks := make([]string, len(c.Networks))
	for i, n := range c.Networks {
		networks[i] = string(n)
	}
	payouts := map[string]any{}
	for f, a := range c.PayoutAddresses {
		payouts[string(f)] = a
	}
	return map[string]any{
		"code": c.Code, "name": c.Name, "networks": networks, "payout_addresses": payouts,
		"auto_create_customers": c.AutoCreateCustomers, "allowed_origins": slices.Clone(c.AllowedOrigins),
	}
}

// connectionDiff returns the attributes that differ between before and
// after, each as {deleted, added} (lago previous_changes).
//
// source: app/services/x402/connections/update_service.rb:80-90
func connectionDiff(before, after *x402.Connection) map[string]any {
	b, a := connectionState(before), connectionState(after)
	out := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(a)) {
		if !reflect.DeepEqual(b[k], a[k]) {
			out[k] = map[string]any{"deleted": b[k], "added": a[k]}
		}
	}
	return out
}
