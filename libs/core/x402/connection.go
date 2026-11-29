package x402

import (
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// FacilitatorKind is the service that verifies and settles payments.
type FacilitatorKind string

// FacilitatorKind values.
const (
	// FacilitatorCoinbaseCDP is "coinbase_cdp": the Coinbase Developer
	// Platform x402 facilitator.
	FacilitatorCoinbaseCDP FacilitatorKind = "coinbase_cdp"
)

// Valid reports whether k is a declared facilitator.
func (k FacilitatorKind) Valid() bool { return k == FacilitatorCoinbaseCDP }

// String returns the stored form of k.
func (k FacilitatorKind) String() string { return string(k) }

// Validation codes of connections and settlements.
const (
	// CodeMixedEnvironments is networks mixing mainnets and testnets.
	CodeMixedEnvironments = "mixed_environments"
	// CodeInvalidChecksum is a mixed-case EVM address with a wrong
	// EIP-55 checksum.
	CodeInvalidChecksum = "invalid_checksum"
	// CodeEnvironmentNotEnabled is networks, or a connection, outside
	// the organization's x402 environment ([Connection.EnvironmentEnabled]).
	CodeEnvironmentNotEnabled = "environment_not_enabled"
	// CodeMainnetNotDowngradable is a stored mainnet connection moved to
	// testnet networks.
	CodeMainnetNotDowngradable = "mainnet_not_downgradable"
	// CodeInvalidCredentials is facilitator credentials it refuses.
	CodeInvalidCredentials = "invalid_credentials"
	// CodePaymentMethodRequired is a facilitator account without a
	// payment method (HTTP 402).
	CodePaymentMethodRequired = "payment_method_required"
	// CodeMissingAccountReadPermission is credentials that cannot read
	// the facilitator project's accounts.
	CodeMissingAccountReadPermission = "missing_account_read_permission"
	// CodeNotInCDPProject is a payout address that is not an account of
	// the credentials' CDP project.
	CodeNotInCDPProject = "not_in_cdp_project"
	// CodeRejectedByCDP is a payout address CDP refuses to look up.
	CodeRejectedByCDP = "rejected_by_cdp"
	// CodeChangedConcurrently is an update whose checked fields another
	// update changed meanwhile.
	CodeChangedConcurrently = "changed_concurrently"
	// CodeSameOrganization is a reference to another organization.
	CodeSameOrganization = "must_belong_to_same_organization"
	// CodeNotOfferedByConnection is a network the connection does not
	// offer.
	CodeNotOfferedByConnection = "not_offered_by_connection"
	// CodeNotConnectionPayoutAddress is a payee other than the
	// connection's payout address.
	CodeNotConnectionPayoutAddress = "not_connection_payout_address"
	// CodeNotConnectionAsset is a token other than the connection's.
	CodeNotConnectionAsset = "not_connection_asset"
)

// Connection is an organization's account at a facilitator: the networks
// and token it accepts, where the money goes, and whether unknown agents
// may pay to become customers (parity §1.36).
//
// source: app/models/x402/connection.rb
type Connection struct {
	// ID identifies the connection.
	ID core.X402ConnectionID
	// OrganizationID owns the connection.
	OrganizationID core.OrganizationID
	// Code is unique among the organization's live connections.
	Code string
	// Name is the display name.
	Name string
	// Facilitator is the facilitator service.
	Facilitator FacilitatorKind
	// Asset is the token accepted on every network.
	Asset AssetCode
	// Networks are the networks payments settle on, all mainnets or all
	// testnets.
	Networks []Network
	// PayoutAddresses is the payee of each family of Networks.
	PayoutAddresses map[Family]string
	// AutoCreateCustomers lets an unknown agent pay.
	AutoCreateCustomers bool
	// AllowedOrigins are the web origins of the organization's resource
	// servers, the domains agents sign in to ([NormalizeOrigin]); 1 to
	// [MaxAllowedOrigins].
	AllowedOrigins []string
	// Secrets holds the sealed facilitator credentials (the CDP API key
	// ID and secret, see [Credentials]); core never opens them.
	Secrets []byte
	// DeletedAt is set once the connection is deleted.
	DeletedAt *time.Time
	// CreatedAt and UpdatedAt are the row timestamps.
	CreatedAt, UpdatedAt time.Time
}

// Credentials are the facilitator credentials sealed in
// [Connection.Secrets].
type Credentials struct {
	// APIKeyID is the CDP API key name.
	APIKeyID string `json:"cdp_api_key_id"`
	// APIKeySecret is the CDP API key secret: an EC private key in PEM,
	// or a base64 Ed25519 key.
	APIKeySecret string `json:"cdp_api_key_secret"`
}

// Validate checks the credentials are set.
func (c Credentials) Validate() error {
	var v core.Validator
	v.Required("cdp_api_key_id", c.APIKeyID)
	v.Required("cdp_api_key_secret", c.APIKeySecret)
	return v.Err()
}

// Families returns the families of the connection's supported networks,
// without repetition, in network order.
func (c *Connection) Families() []Family {
	var out []Family
	for _, n := range c.Networks {
		if f, ok := n.Family(); ok && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// Offers reports whether the connection settles on n.
func (c *Connection) Offers(n Network) bool { return slices.Contains(c.Networks, n) }

// Normalize stores the EVM payout address checksummed and the allowed
// origins normalized.
//
// source: app/models/x402/connection.rb:66-76
func (c *Connection) Normalize() {
	if a, ok := c.PayoutAddresses[FamilyEVM]; ok {
		c.PayoutAddresses[FamilyEVM] = NormalizeAddress(a, FamilyEVM)
	}
	if c.AllowedOrigins != nil {
		c.AllowedOrigins = NormalizeOrigins(c.AllowedOrigins)
	}
}

// knownNetworks returns the supported networks of c.
func (c *Connection) knownNetworks() []Network {
	out := make([]Network, 0, len(c.Networks))
	for _, n := range c.Networks {
		if n.Valid() {
			out = append(out, n)
		}
	}
	return out
}

// EnvironmentOf returns the x402 environment of an organization: mainnet
// when it runs x402 on mainnets, testnet otherwise (lago's x402_mainnet
// feature flag, an organization setting in Tanvo).
func EnvironmentOf(mainnet bool) Environment {
	if mainnet {
		return EnvironmentMainnet
	}
	return EnvironmentTestnet
}

// EnvironmentEnabled reports whether every supported network of c is in
// env, the organization's environment.
//
// source: app/models/x402/connection.rb:44-46
func (c *Connection) EnvironmentEnabled(env Environment) bool {
	for _, n := range c.knownNetworks() {
		if e, _ := n.Environment(); e != env {
			return false
		}
	}
	return true
}

// Mainnet reports whether c settles on a mainnet.
//
// source: app/models/x402/connection.rb:48-50
func (c *Connection) Mainnet() bool { return anyMainnet(c.Networks) }

func anyMainnet(networks []Network) bool {
	for _, n := range networks {
		if e, ok := n.Environment(); ok && e == EnvironmentMainnet {
			return true
		}
	}
	return false
}

// Validate checks the connection: code, name, sealed secrets and networks
// set; supported networks of one environment, env, the organization's,
// and not testnets when stored (the networks of the stored row, nil for
// a new connection) has a mainnet; a payout address of each network
// family, each a valid address of its family, the errors keyed by
// family; 1 to [MaxAllowedOrigins] normalized origins.
//
// source: app/models/x402/connection.rb:28-140
func (c *Connection) Validate(env Environment, stored []Network) error {
	var v core.Validator
	v.Required("code", c.Code)
	v.Required("name", c.Name)
	v.Enum("facilitator", c.Facilitator)
	v.Enum("asset", c.Asset)
	v.Check(len(c.Secrets) > 0, "secrets", core.CodeRequired)
	if len(c.Networks) == 0 {
		v.Add("networks", core.CodeRequired)
	}
	envs := map[Environment]bool{}
	known := 0
	for _, n := range c.Networks {
		if e, ok := n.Environment(); ok {
			envs[e] = true
			known++
		}
	}
	v.Check(known == len(c.Networks), "networks", core.CodeInvalid)
	switch {
	case len(envs) > 1:
		v.Add("networks", CodeMixedEnvironments)
	case !c.EnvironmentEnabled(env):
		v.Add("networks", CodeEnvironmentNotEnabled)
	case envs[EnvironmentTestnet] && anyMainnet(stored):
		v.Add("networks", CodeMainnetNotDowngradable)
	}
	c.validatePayouts(&v)
	c.validateOrigins(&v)
	return v.Err()
}

// validateOrigins checks the allowed origins.
//
// source: app/models/x402/connection.rb:78-90
func (c *Connection) validateOrigins(v *core.Validator) {
	if len(c.AllowedOrigins) == 0 {
		v.Add("allowed_origins", core.CodeRequired)
	}
	for _, o := range c.AllowedOrigins {
		if n, ok := NormalizeOrigin(o); !ok || n != o {
			v.Add("allowed_origins", core.CodeInvalidFormat)
			break
		}
	}
	v.Check(len(c.AllowedOrigins) <= MaxAllowedOrigins, "allowed_origins", core.CodeTooLong)
}

func (c *Connection) validatePayouts(v *core.Validator) {
	if len(c.PayoutAddresses) == 0 {
		v.Add("payout_addresses", core.CodeInvalid)
		return
	}
	for f := range c.PayoutAddresses {
		if !f.Valid() {
			v.Add("payout_addresses", core.CodeInvalid)
			return
		}
	}
	for _, f := range []Family{FamilyEVM, FamilySVM} {
		a, ok := c.PayoutAddresses[f]
		field := PayoutField(f)
		switch {
		case !ok:
		case ValidAddress(a, f):
		case f == FamilyEVM && IsEVMAddress(a):
			v.Add(field, CodeInvalidChecksum)
		default:
			v.Add(field, core.CodeInvalidFormat)
		}
	}
	for _, f := range c.Families() {
		if _, ok := c.PayoutAddresses[f]; !ok {
			v.Add(PayoutField(f), core.CodeRequired)
		}
	}
}

// PayoutField is the field path of the payout address of f.
func PayoutField(f Family) string { return "payout_addresses." + string(f) }
