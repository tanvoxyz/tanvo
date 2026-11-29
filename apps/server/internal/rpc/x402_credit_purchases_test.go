package rpc_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/period"
	logv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/log/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/log/v1/logv1connect"
	x402v1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1"
)

// The credit purchase of ten dollars on Base Sepolia, paying out to
// connEVM.
//
// source: spec/requests/api/v1/x402/credit_purchases_controller_spec.rb:6-40
const (
	purchaseRequirements = `{"scheme":"exact","network":"eip155:84532","amount":"10000000",
		"asset":"0x036CbD53842c5426634e7929541eC2318f3dCF7e","payTo":"` + connEVM + `",
		"maxTimeoutSeconds":60,"extra":{"name":"USDC","version":"2"}}`
	purchaseKey = "agent-request-0001"
)

func purchasePayment(validBefore string) string {
	return `{"x402Version":2,"accepted":` + purchaseRequirements + `,
		"payload":{"signature":"0x` + strings.Repeat("ab", 65) + `","authorization":{
			"from":"0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2","to":"` + connEVM + `",
			"value":"10000000","validAfter":"0","validBefore":"` + validBefore + `",
			"nonce":"0x8568d530303a96028f64623cfc5c7bbb166c4aa2889b25bbe09e1d699193f174"}}}`
}

func structOf(t *testing.T, s string) *structpb.Struct {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	st, err := structpb.NewStruct(m)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// source: spec/requests/api/v1/x402/credit_purchases_controller_spec.rb
func TestCreateX402CreditPurchase(t *testing.T) {
	c := newConnSetup(t)
	c.mustCreate(t)
	c.s.Fixtures.Plan(period.Monthly, 0, func(p *catalog.Plan) { p.Code = "agent_api" })
	c.cdp.answer("/platform/v2/x402/verify", 200, `{"isValid":true,"payer":"0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2"}`)
	c.cdp.answer("/platform/v2/x402/settle", 200, `{"network":"eip155:84532","payer":"0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2","success":true,"transaction":"0xefad33f01282b3a8b18893a9eb0aecbc2fc210ffcfa7fda7ca79f14c8822963a"}`)
	validBefore := strconv.FormatInt(c.s.Clock.Now().Unix()+60, 10)
	req := x402v1.CreateX402CreditPurchaseRequest_builder{CreditPurchase: x402v1.X402CreditPurchase_builder{
		ConnectionCode: new("my_cdp"), PlanCode: new("agent_api"), WalletCode: new("agent_credits"),
		Wallet: x402v1.X402WalletShape_builder{
			Name: new("Agent credits"), Currency: new("USD"), RateAmount: new("0.001"),
		}.Build(),
		Payment:             structOf(t, purchasePayment(validBefore)),
		PaymentRequirements: structOf(t, purchaseRequirements),
		IdempotencyKey:      new(purchaseKey),
	}.Build()}.Build()

	resp, err := c.client().CreateX402CreditPurchase(t.Context(), req)
	if err != nil {
		t.Fatalf("CreateX402CreditPurchase: %v", err)
	}
	st := resp.GetX402Settlement()
	if st.GetStatus() != x402v1.X402SettlementStatus_X402_SETTLEMENT_STATUS_SETTLED || st.GetReplayed() ||
		st.GetTransactionHash() != "0xefad33f01282b3a8b18893a9eb0aecbc2fc210ffcfa7fda7ca79f14c8822963a" ||
		st.GetCreditsGranted() != "10000.00000" || st.GetSettledAmountCents() != 1000 || st.HasReconcileAfter() {
		t.Errorf("got settlement = %v, want = settled, 10000 credits for 1000 cents", st)
	}
	if st.GetExternalSubscriptionId() != "x402_0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2_agent_api" ||
		!st.HasSubscriptionStartedAt() || st.GetCustomerId() == "" || st.GetWalletTransactionId() == "" {
		t.Errorf("got grant = %v, want = the agent's customer, subscription and wallet transaction", st)
	}

	again, err := c.client().CreateX402CreditPurchase(t.Context(), req)
	if err != nil {
		t.Fatalf("CreateX402CreditPurchase replay: %v", err)
	}
	if !again.GetX402Settlement().GetReplayed() || again.GetX402Settlement().GetId() != st.GetId() {
		t.Errorf("got replay = %v, want = the same settlement, replayed", again.GetX402Settlement())
	}

	other := x402v1.CreateX402CreditPurchaseRequest_builder{CreditPurchase: x402v1.X402CreditPurchase_builder{
		ConnectionCode: new("my_cdp"), PlanCode: new("agent_api"), WalletCode: new("agent_credits"),
		Payment:             structOf(t, purchasePayment(validBefore)),
		PaymentRequirements: structOf(t, purchaseRequirements),
		IdempotencyKey:      new("agent-request-0002"),
	}.Build()}.Build()
	_, err = c.client().CreateX402CreditPurchase(t.Context(), other)
	wantViolations(t, err, rpc.FieldViolation{Field: "base", Reason: "payment_already_settled"})

	c.writer.Flush(t.Context())
	logs, err := logv1connect.NewLogServiceClient(c.s.Connect(c.s.APIKey)).ListApiLogs(t.Context(), logv1.ListApiLogsRequest_builder{}.Build())
	if err != nil {
		t.Fatal(err)
	}
	var masked bool
	for _, l := range logs.GetApiLogs() {
		if p, ok := l.GetRequestBody().AsMap()["credit_purchase"].(map[string]any); ok {
			masked = p["idempotency_key"] == "[FILTERED]"
			if !masked {
				t.Errorf("got logged purchase = %v, want = a masked idempotency key", p)
			}
		}
	}
	if !masked {
		t.Error("got no logged credit purchase, want = one")
	}
}
