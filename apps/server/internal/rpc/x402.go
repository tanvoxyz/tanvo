package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	x402v1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1/x402v1connect"
)

// ReasonThirdPartyError is the reason of a failure of a third party the
// RPC relies on, such as an x402 facilitator (lago "third_party_error").
const ReasonThirdPartyError = "third_party_error"

// X402 serves tanvo.x402.v1.X402Service over the x402 payment service
// (lago Api::V1::X402::GateChecksController and ConnectionsController).
type X402 struct {
	x402v1connect.UnimplementedX402ServiceHandler

	svc *x402pay.Service
}

var _ x402v1connect.X402ServiceHandler = (*X402)(nil)

// NewX402 returns the service over svc.
func NewX402(svc *x402pay.Service) *X402 { return &X402{svc: svc} }

// CheckX402Gate implements X402Service.CheckX402Gate.
//
// source: app/controllers/api/v1/x402/gate_checks_controller.rb
func (s *X402) CheckX402Gate(ctx context.Context, req *x402v1.CheckX402GateRequest) (*x402v1.CheckX402GateResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	in := x402pay.GateCheckInput{
		ConnectionCode:     req.GetConnectionCode(),
		Resource:           req.GetResource(),
		PlanCode:           req.GetPlanCode(),
		WalletCode:         req.GetWalletCode(),
		BillableMetricCode: req.GetBillableMetricCode(),
		AmountCents:        Opt(req.HasAmountCents(), req.GetAmountCents()),

		EstimatedCallCostCents: Opt(req.HasEstimatedCallCostCents(), req.GetEstimatedCallCostCents()),
	}
	if req.HasSiwx() {
		in.SignIn = req.GetSiwx().AsInterface()
	}
	res, err := s.svc.GateCheck(ctx, p.OrganizationID, in)
	if err != nil {
		return nil, x402Error(ctx, err)
	}
	requirements := make([]*x402v1.X402PaymentRequirement, len(res.Requirements))
	for i, r := range res.Requirements {
		extra, err := structpb.NewStruct(r.Extra)
		if err != nil {
			return nil, Error(ctx, fmt.Errorf("x402 requirement extra: %w", err))
		}
		requirements[i] = x402v1.X402PaymentRequirement_builder{
			Scheme: new(r.Scheme), Network: new(string(r.Network)), Asset: new(string(r.Asset)),
			AssetAddress: new(r.AssetAddress), Extra: extra, PayTo: new(r.PayTo),
			AmountAtomic: new(r.AmountAtomic), MaxTimeoutSeconds: new(int32(r.MaxTimeoutSeconds)),
		}.Build()
	}
	chains := make([]string, len(res.SignInChains))
	for i, n := range res.SignInChains {
		chains[i] = string(n)
	}
	b := x402v1.CheckX402GateResponse_builder{
		BalanceCredits:         new(Decimal(res.BalanceCredits)),
		Requirements:           requirements,
		ExternalSubscriptionId: Opt(res.ExternalSubscriptionID != "", res.ExternalSubscriptionID),
		SignInChains:           chains,
	}
	if res.SubscriptionStartedAt != nil {
		b.SubscriptionStartedAt = timestamppb.New(*res.SubscriptionStartedAt)
	}
	return b.Build(), nil
}

// x402Error maps an x402 service error: a facilitator failure is
// Unavailable with reason third_party_error and an ErrorInfo naming the
// facilitator and its failure (lago's 422 third_party_error, whose
// error_details carry the same); anything else is [Error].
func x402Error(ctx context.Context, err error) error {
	tp, ok := errors.AsType[*x402pay.ThirdPartyError](err)
	if !ok {
		return Error(ctx, err)
	}
	detail := tp.Message
	if fe, ok := errors.AsType[*x402.FacilitatorError](tp.Err); ok {
		detail = fe.Message
	}
	e := connect.NewError(connect.CodeUnavailable, tp.Message)
	info := &errdetails.ErrorInfo{
		Reason: ReasonThirdPartyError, Domain: ErrorDomain,
		Metadata: map[string]string{"third_party": string(tp.ThirdParty), "thirdparty_error": detail},
	}
	if d, derr := connectproto.NewErrorDetail(info); derr == nil {
		e = e.WithDetail(d)
	}
	return e
}

// x402ConnectionUpdateFields are the update_mask paths of
// UpdateX402Connection.
var x402ConnectionUpdateFields = []string{
	"code", "name", "networks", "payout_addresses", "auto_create_customers", "allowed_origins",
	"cdp_api_key_id", "cdp_api_key_secret",
}

// CreateX402Connection implements X402Service.CreateX402Connection.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (create)
func (s *X402) CreateX402Connection(ctx context.Context, req *x402v1.CreateX402ConnectionRequest) (*x402v1.CreateX402ConnectionResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	b := req.GetX402Connection()
	in := x402pay.ConnectionInput{
		Code: b.GetCode(), Name: b.GetName(),
		Facilitator: x402FacilitatorKind(b.GetFacilitator()), Asset: x402AssetCode(b.GetAsset()),
		Networks: x402Networks(b.GetNetworks()), PayoutAddresses: x402Payouts(b.GetPayoutAddresses()),
		AllowedOrigins: slices.Clone(b.GetAllowedOrigins()),
		Credentials:    x402.Credentials{APIKeyID: b.GetCdpApiKeyId(), APIKeySecret: b.GetCdpApiKeySecret()},
	}
	if b.HasAutoCreateCustomers() {
		in.AutoCreateCustomers = new(b.GetAutoCreateCustomers())
	}
	c, err := s.svc.CreateConnection(ctx, p.OrganizationID, in)
	if err != nil {
		return nil, x402ConnectionError(ctx, err)
	}
	return x402v1.CreateX402ConnectionResponse_builder{X402Connection: x402ConnectionProto(c)}.Build(), nil
}

// GetX402Connection implements X402Service.GetX402Connection.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (show)
func (s *X402) GetX402Connection(ctx context.Context, req *x402v1.GetX402ConnectionRequest) (*x402v1.GetX402ConnectionResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	c, err := s.lookup(p.OrganizationID).Find(ctx, "x402_connection_id", req.GetX402ConnectionId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	return x402v1.GetX402ConnectionResponse_builder{X402Connection: x402ConnectionProto(c)}.Build(), nil
}

// ListX402Connections implements X402Service.ListX402Connections.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (index)
func (s *X402) ListX402Connections(ctx context.Context, req *x402v1.ListX402ConnectionsRequest) (*x402v1.ListX402ConnectionsResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	page, err := s.svc.ListConnections(ctx, p.OrganizationID, Page(req.GetPageSize(), req.GetPageToken()))
	if err != nil {
		return nil, Error(ctx, err)
	}
	return x402v1.ListX402ConnectionsResponse_builder{
		X402Connections: Items(page, x402ConnectionProto),
		NextPageToken:   new(page.NextToken),
	}.Build(), nil
}

// UpdateX402Connection implements X402Service.UpdateX402Connection.
// x402_connection.id is an ID or code:<code>. The fields updated are the
// update_mask paths or, without one, the fields set.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (update)
func (s *X402) UpdateX402Connection(ctx context.Context, req *x402v1.UpdateX402ConnectionRequest) (*x402v1.UpdateX402ConnectionResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	b := req.GetX402Connection()
	paths, err := UpdatePaths(req.GetUpdateMask(), x402ConnectionUpdateFields, func(path string) bool {
		switch path {
		case "code":
			return b.HasCode()
		case "name":
			return b.HasName()
		case "networks":
			return len(b.GetNetworks()) > 0
		case "payout_addresses":
			return len(b.GetPayoutAddresses()) > 0
		case "auto_create_customers":
			return b.HasAutoCreateCustomers()
		case "allowed_origins":
			return len(b.GetAllowedOrigins()) > 0
		case "cdp_api_key_id":
			return b.HasCdpApiKeyId()
		case "cdp_api_key_secret":
			return b.HasCdpApiKeySecret()
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	cur, err := s.lookup(p.OrganizationID).Find(ctx, "x402_connection.id", b.GetId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	var u x402pay.ConnectionUpdate
	for _, path := range paths {
		switch path {
		case "code":
			u.Code = core.Some(b.GetCode())
		case "name":
			u.Name = core.Some(b.GetName())
		case "networks":
			u.Networks = core.Some(x402Networks(b.GetNetworks()))
		case "payout_addresses":
			u.PayoutAddresses = core.Some(x402Payouts(b.GetPayoutAddresses()))
		case "auto_create_customers":
			u.AutoCreateCustomers = core.Some(b.GetAutoCreateCustomers())
		case "allowed_origins":
			u.AllowedOrigins = core.Some(slices.Clone(b.GetAllowedOrigins()))
		case "cdp_api_key_id":
			u.APIKeyID = core.Some(b.GetCdpApiKeyId())
		case "cdp_api_key_secret":
			u.APIKeySecret = core.Some(b.GetCdpApiKeySecret())
		}
	}
	c, err := s.svc.UpdateConnection(ctx, p.OrganizationID, cur.Code, u)
	if err != nil {
		return nil, x402ConnectionError(ctx, err)
	}
	return x402v1.UpdateX402ConnectionResponse_builder{X402Connection: x402ConnectionProto(c)}.Build(), nil
}

// DeleteX402Connection implements X402Service.DeleteX402Connection.
//
// source: app/controllers/api/v1/x402/connections_controller.rb (destroy)
func (s *X402) DeleteX402Connection(ctx context.Context, req *x402v1.DeleteX402ConnectionRequest) (*x402v1.DeleteX402ConnectionResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := s.lookup(p.OrganizationID).Find(ctx, "x402_connection_id", req.GetX402ConnectionId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	c, err := s.svc.DeleteConnection(ctx, p.OrganizationID, cur.Code)
	if err != nil {
		return nil, Error(ctx, err)
	}
	return x402v1.DeleteX402ConnectionResponse_builder{X402Connection: x402ConnectionProto(c)}.Build(), nil
}

func (s *X402) lookup(org core.OrganizationID) Lookup[core.X402ConnectionID, *x402.Connection] {
	return Lookup[core.X402ConnectionID, *x402.Connection]{
		ByID: func(ctx context.Context, id core.X402ConnectionID) (*x402.Connection, error) {
			return s.svc.GetConnectionByID(ctx, org, id)
		},
		ByCode: func(ctx context.Context, code string) (*x402.Connection, error) {
			return s.svc.GetConnection(ctx, org, code)
		},
	}
}

// x402ConnectionError maps the connection service errors, whose field
// paths are the connection's, onto the request's x402_connection
// message; facilitator failures are [x402Error].
func x402ConnectionError(ctx context.Context, err error) error {
	if v, ok := validationViolations("x402_connection.", err); ok {
		return withReason(InvalidArgument("invalid x402 connection", v), ReasonValidationErrors)
	}
	return x402Error(ctx, err)
}

func x402FacilitatorKind(f x402v1.X402Facilitator) x402.FacilitatorKind {
	if f == x402v1.X402Facilitator_X402_FACILITATOR_COINBASE_CDP {
		return x402.FacilitatorCoinbaseCDP
	}
	return ""
}

func x402AssetCode(a x402v1.X402Asset) x402.AssetCode {
	if a == x402v1.X402Asset_X402_ASSET_USDC {
		return x402.AssetUSDC
	}
	return ""
}

func x402Networks(ns []string) []x402.Network {
	out := make([]x402.Network, len(ns))
	for i, n := range ns {
		out[i] = x402.Network(n)
	}
	return out
}

func x402Payouts(m map[string]string) map[x402.Family]string {
	out := make(map[x402.Family]string, len(m))
	for k, v := range m {
		out[x402.Family(k)] = v
	}
	return out
}

func x402ConnectionProto(c *x402.Connection) *x402v1.X402Connection {
	networks := make([]string, len(c.Networks))
	for i, n := range c.Networks {
		networks[i] = string(n)
	}
	payouts := make(map[string]string, len(c.PayoutAddresses))
	for k, v := range maps.All(c.PayoutAddresses) {
		payouts[string(k)] = v
	}
	facilitator := x402v1.X402Facilitator_X402_FACILITATOR_UNSPECIFIED
	if c.Facilitator == x402.FacilitatorCoinbaseCDP {
		facilitator = x402v1.X402Facilitator_X402_FACILITATOR_COINBASE_CDP
	}
	asset := x402v1.X402Asset_X402_ASSET_UNSPECIFIED
	if c.Asset == x402.AssetUSDC {
		asset = x402v1.X402Asset_X402_ASSET_USDC
	}
	return x402v1.X402Connection_builder{
		Id: new(c.ID.String()), OrganizationId: new(c.OrganizationID.String()),
		Code: new(c.Code), Name: new(c.Name), Facilitator: &facilitator, Asset: &asset,
		Networks: networks, PayoutAddresses: payouts, AutoCreateCustomers: new(c.AutoCreateCustomers),
		AllowedOrigins: slices.Clone(c.AllowedOrigins),
		CreatedAt:      Timestamp(c.CreatedAt), UpdatedAt: Timestamp(c.UpdatedAt),
	}.Build()
}

// CreateX402CreditPurchase implements X402Service.CreateX402CreditPurchase.
//
// source: app/controllers/api/v1/x402/credit_purchases_controller.rb
func (s *X402) CreateX402CreditPurchase(ctx context.Context, req *x402v1.CreateX402CreditPurchaseRequest) (*x402v1.CreateX402CreditPurchaseResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	b := req.GetCreditPurchase()
	payment, err := x402Object(b.GetPayment())
	if err != nil {
		return nil, Error(ctx, err)
	}
	requirements, err := x402Object(b.GetPaymentRequirements())
	if err != nil {
		return nil, Error(ctx, err)
	}
	in := x402pay.CreditPurchaseInput{
		ConnectionCode: b.GetConnectionCode(), PlanCode: b.GetPlanCode(), WalletCode: b.GetWalletCode(),
		Payment: payment, PaymentRequirements: requirements,
		IdempotencyKey: Opt(b.HasIdempotencyKey(), b.GetIdempotencyKey()),
	}
	if b.HasWallet() {
		w := b.GetWallet()
		in.Wallet = &x402pay.WalletShape{
			Name: Opt(w.HasName(), w.GetName()), Currency: w.GetCurrency(), RateAmount: w.GetRateAmount(),
			PaidTopUpMinAmountCents: Opt(w.HasPaidTopUpMinAmountCents(), w.GetPaidTopUpMinAmountCents()),
			PaidTopUpMaxAmountCents: Opt(w.HasPaidTopUpMaxAmountCents(), w.GetPaidTopUpMaxAmountCents()),
		}
	}
	out, err := s.svc.PurchaseCredits(ctx, p.OrganizationID, in)
	if err != nil {
		return nil, x402Error(ctx, err)
	}
	return x402v1.CreateX402CreditPurchaseResponse_builder{X402Settlement: x402SettlementProto(out)}.Build(), nil
}

// x402Object decodes a Struct into the JSON object it carries, its
// numbers kept as JSON numbers; nil stays nil.
func x402Object(st *structpb.Struct) (x402.Object, error) {
	if st == nil {
		return nil, nil
	}
	b, err := protojson.Marshal(st)
	if err != nil {
		return nil, fmt.Errorf("encode x402 object: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var o x402.Object
	if err := d.Decode(&o); err != nil {
		return nil, fmt.Errorf("decode x402 object: %w", err)
	}
	return o, nil
}

// x402SettlementStatus maps a settlement status to the API enum.
func x402SettlementStatus(st x402.SettlementStatus) x402v1.X402SettlementStatus {
	switch st {
	case x402.SettlementStatusPending:
		return x402v1.X402SettlementStatus_X402_SETTLEMENT_STATUS_PENDING
	case x402.SettlementStatusSettled:
		return x402v1.X402SettlementStatus_X402_SETTLEMENT_STATUS_SETTLED
	case x402.SettlementStatusFailed:
		return x402v1.X402SettlementStatus_X402_SETTLEMENT_STATUS_FAILED
	}
	return x402v1.X402SettlementStatus_X402_SETTLEMENT_STATUS_UNSPECIFIED
}

// x402SettlementProto renders a credit purchase's settlement.
//
// source: app/serializers/v1/x402/settlement_serializer.rb
func x402SettlementProto(c *x402pay.CreditPurchase) *x402v1.X402Settlement {
	st := c.Settlement
	b := x402v1.X402Settlement_builder{
		Id: new(st.ID.String()), Status: new(x402SettlementStatus(st.Status)), Replayed: new(c.Replayed),
		Network: new(string(st.Network)), PayerAddress: new(st.PayerAddress), SettledAmountCents: new(st.SettledAmountCents),
		CustomerId:          Opt(!st.CustomerID.IsZero(), st.CustomerID.String()),
		WalletTransactionId: Opt(!st.WalletTransactionID.IsZero(), st.WalletTransactionID.String()),
	}
	if st.Status == x402.SettlementStatusSettled {
		b.TransactionHash = st.TransactionHash
	}
	if st.Status == x402.SettlementStatusPending {
		b.ReconcileAfter = TimestampPtr(st.ReconcileAfter)
	}
	if sub := c.Subscription; sub != nil {
		b.ExternalSubscriptionId = new(sub.ExternalID)
		b.SubscriptionStartedAt = TimestampPtr(sub.StartedAt)
	}
	if c.CreditsGranted != nil {
		b.CreditsGranted = new(Decimal(*c.CreditsGranted))
	}
	return b.Build()
}
