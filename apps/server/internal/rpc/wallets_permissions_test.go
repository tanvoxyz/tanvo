package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
	commonv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/common/v1"
	walletv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/wallet/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/wallet/v1/walletv1connect"
)

// memberWithPermissions returns the session of a member whose only role
// is a custom one holding perms.
func memberWithPermissions(t *testing.T, s *rpctest.Server, email string, perms ...string) rpctest.Credential {
	t.Helper()
	ctx := t.Context()
	created, err := accessv1connect.NewMemberServiceClient(s.Connect(s.Session)).CreateRole(ctx, accessv1.CreateRoleRequest_builder{Role: accessv1.Role_builder{
		Code: new("limited"), Name: new("Limited"), Permissions: perms,
	}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	m := member(t, s, email, permission.BuiltInRoleFinance)
	m.RoleIDs = []core.RoleID{core.MustParseID[core.RoleID](created.GetRole().GetId())}
	if err := s.Store.InTx(ctx, func(ctx context.Context, r port.Repos) error { return r.Memberships.Update(ctx, m) }); err != nil {
		t.Fatal(err)
	}
	return session(t, s, m)
}

func TestWalletPrivilegedParams(t *testing.T) {
	f := newWalletFixture(t)
	limited := walletv1connect.NewWalletServiceClient(f.s.Connect(memberWithPermissions(t, f.s, "topup@hooli.com", "wallets:create", "wallets:top_up")))
	admin := walletv1connect.NewWalletServiceClient(f.s.Connect(f.s.Session))
	existing, err := f.create(t, f.walletInput())
	if err != nil {
		t.Fatal(err)
	}
	rule := []*walletv1.RecurringTransactionRule{walletv1.RecurringTransactionRule_builder{
		Trigger: new(walletv1.RecurringTrigger_RECURRING_TRIGGER_INTERVAL), Interval: new(commonv1.Interval_INTERVAL_MONTHLY), PaidCredits: new("5"),
	}.Build()}
	const (
		createSpec = "spec/graphql/mutations/wallets/create_spec.rb:"
		topUpSpec  = "spec/graphql/mutations/wallet_transactions/create_spec.rb:"
	)
	tests := []struct {
		name   string
		source string
		c      walletv1connect.WalletServiceClient
		wallet func(w *walletv1.Wallet)
		tx     *walletv1.CreateWalletTransactionRequest
		denied bool
	}{
		{name: "create with paid credits", source: createSpec + "581", c: limited, wallet: func(w *walletv1.Wallet) { w.SetPaidCredits("10") }},
		{name: "create with zero granted credits", source: createSpec + "586", c: limited, wallet: func(w *walletv1.Wallet) { w.SetPaidCredits("0"); w.SetGrantedCredits("0") }},
		{name: "create granting credits", source: createSpec + "606", c: limited, wallet: func(w *walletv1.Wallet) { w.SetGrantedCredits("10") }, denied: true},
		{name: "create ignoring paid top-up limits", source: createSpec + "616", c: limited, wallet: func(w *walletv1.Wallet) { w.SetIgnorePaidTopUpLimitsOnCreation(true) }, denied: true},
		{name: "create with a recurring rule", source: createSpec + "627", c: limited, wallet: func(w *walletv1.Wallet) { w.SetRecurringTransactionRules(rule) }, denied: true},
		{name: "create granting credits as admin", source: createSpec + "606", c: admin, wallet: func(w *walletv1.Wallet) { w.SetGrantedCredits("10") }},
		{name: "top-up granting credits", source: topUpSpec + "114", c: limited, tx: walletv1.CreateWalletTransactionRequest_builder{GrantedCredits: new("10")}.Build(), denied: true},
		{name: "top-up voiding credits", source: topUpSpec + "124", c: limited, tx: walletv1.CreateWalletTransactionRequest_builder{VoidedCredits: new("1")}.Build(), denied: true},
		{name: "paid top-up with the form defaults", source: topUpSpec + "141", c: limited, tx: walletv1.CreateWalletTransactionRequest_builder{PaidCredits: new("10"), GrantedCredits: new("0"), IgnorePaidTopUpLimits: new(false)}.Build()},
		{name: "top-up ignoring paid top-up limits", source: topUpSpec + "181", c: limited, tx: walletv1.CreateWalletTransactionRequest_builder{PaidCredits: new("10"), IgnorePaidTopUpLimits: new(true)}.Build(), denied: true},
		{name: "top-up granting credits as admin", source: topUpSpec + "114", c: admin, tx: walletv1.CreateWalletTransactionRequest_builder{GrantedCredits: new("10")}.Build()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			var err error
			if tt.tx != nil {
				tt.tx.SetWalletId(existing.GetId())
				_, err = tt.c.CreateWalletTransaction(t.Context(), tt.tx)
			} else {
				w := f.walletInput()
				w.SetCustomerId(rpc.ExternalIDPrefix + f.s.Fixtures.Customer().ExternalID)
				tt.wallet(w)
				_, err = tt.c.CreateWallet(t.Context(), walletv1.CreateWalletRequest_builder{Wallet: w}.Build())
			}
			if got := connect.CodeOf(err) == connect.CodePermissionDenied; got != tt.denied {
				t.Errorf("denied got = %v (%v), want = %v", got, err, tt.denied)
			}
			if !tt.denied && err != nil {
				t.Errorf("got err = %v, want = nil", err)
			}
		})
	}
}
