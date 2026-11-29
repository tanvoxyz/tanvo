package rpc

import (
	"encoding/json"
	"reflect"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/tanvoxyz/tanvo/libs/billing/invoicing"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// A product fee names its catalog records, their invoice names falling
// back to their names, and the values it was billed on by key.
//
// source: spec/serializers/v2/fee_serializer_spec.rb:69-129
func TestFeeProductProto(t *testing.T) {
	t.Parallel()
	id := func(n string) string { return "00000000-0000-0000-0000-00000000000" + n }
	display, eu, us := "Compute", "eu", "us"
	f := &invoice.Fee{
		ProductID:              core.MustParseID[core.ProductID](id("1")),
		ProductFilterID:        core.MustParseID[core.ProductFilterID](id("2")),
		SubscriptionRateCardID: core.MustParseID[core.SubscriptionRateCardID](id("3")),
		RateCardRateID:         core.MustParseID[core.RateCardRateID](id("4")),
	}
	p := &invoicing.FeeProduct{
		Product:      &catalog.Product{Code: "compute", Name: "Compute product", InvoiceDisplayName: &display},
		Category:     &catalog.ProductCategory{ID: core.MustParseID[core.ProductCategoryID](id("5")), Code: "infra", Name: "Infrastructure"},
		Filter:       &catalog.ProductFilter{Code: "eu", Name: "Europe"},
		FilterValues: map[string][]*string{"tier": {nil}, "region": {&us, &eu}},
		RateCard:     &catalog.RateCard{ID: core.MustParseID[core.RateCardID](id("6")), Code: "compute-usd"},
		Rate:         &catalog.Rate{Code: "base"},

		ContractRateCard: &subscription.RateCard{},
	}
	got, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(feeProductProto(f, p))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"product_id":"` + id("1") + `","product_code":"compute","product_invoice_display_name":"Compute",` +
		`"product_category_id":"` + id("5") + `","product_category_code":"infra","product_category_invoice_display_name":"Infrastructure",` +
		`"product_filter_id":"` + id("2") + `","product_filter_code":"eu","product_filter_invoice_display_name":"Europe",` +
		`"product_filter_values":[{"key":"region","value":"us"},{"key":"region","value":"eu"},{"key":"tier"}],` +
		`"rate_card_id":"` + id("6") + `","rate_card_code":"compute-usd","contract_rate_card_id":"` + id("3") + `",` +
		`"rate_id":"` + id("4") + `","rate_code":"base"}`
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("feeProductProto() got = %s, want = %s", got, want)
	}
}
