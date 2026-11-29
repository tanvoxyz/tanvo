package wallet

import (
	"testing"

	"github.com/tanvoxyz/tanvo/libs/money"
)

// source: app/models/wallet_credit.rb:7 (from_amount_cents: amount.fdiv(rate), stored in numeric(30,5))
func TestCreditsFromMinor(t *testing.T) {
	eur := money.MustCurrency("EUR")
	tests := []struct {
		name   string
		amount int64
		rate   string
		want   string
	}{
		{"exact", 1000, "1", "10"},
		{"rounded half up", 2000, "3", "6.66667"},
		{"rounded down", 1000, "3", "3.33333"},
		{"small rate", 103, "0.001", "1030"},
	}
	for _, tt := range tests {
		got := CreditsFromMinor(tt.amount, eur, money.MustParse(tt.rate))
		if want := money.MustParse(tt.want); !got.Equal(want) {
			t.Errorf("%s: got = %s, want = %s", tt.name, got, want)
		}
	}
}

func TestCreditForMinor(t *testing.T) {
	t.Log("source: spec/models/wallet_credit_spec.rb:55-71")
	got := CreditForMinor(1000, money.MustCurrency("EUR"), money.MustParse("3000"))
	if want := money.MustParse("0.00333"); got.Amount != 1000 || !got.Credits.Equal(want) {
		t.Errorf("got = %s credits for %d, want = %s for 1000", got.Credits, got.Amount, want)
	}
}

func TestCreditFromHalfMinor(t *testing.T) {
	t.Log("source: spec/models/wallet_credit_spec.rb:119-133")
	got, err := CreditFromMinor(money.MustParse("1234.5"), money.MustCurrency("EUR"), money.MustParse("1"))
	if err != nil {
		t.Fatal(err)
	}
	if want := money.MustParse("12.35"); got.Amount != 1235 || !got.Credits.Equal(want) {
		t.Errorf("got = %s credits for %d, want = %s for 1235", got.Credits, got.Amount, want)
	}
}
