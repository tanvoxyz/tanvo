package deduct_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core/coupon"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// Creating, updating, deleting and terminating a coupon each send one
// webhook with the coupon; terminating it again, by hand or on expiry,
// sends none.
func TestCouponWebhooks(t *testing.T) {
	tests := []struct {
		name string
		do   func(t *testing.T, f *fixture)
		want []webhook.EventType
	}{
		// source: spec/services/coupons/create_service_spec.rb:41
		{name: "created", do: func(t *testing.T, f *fixture) {
			mustOK(t, f.s.CreateCoupon(f.h.Ctx, newCoupon(f.h, "beer")))
		}, want: []webhook.EventType{webhook.EventTypeCouponCreated}},
		// source: spec/services/coupons/update_service_spec.rb:51
		{name: "updated", do: func(t *testing.T, f *fixture) {
			c := f.h.FixedAmountCoupon(10)
			_, err := f.s.UpdateCoupon(f.h.Ctx, f.h.OrgID(), c.ID, func(c *coupon.Coupon) { c.Name = "renamed" })
			mustOK(t, err)
		}, want: []webhook.EventType{webhook.EventTypeCouponUpdated}},
		// source: spec/services/coupons/destroy_service_spec.rb:38
		{name: "deleted", do: func(t *testing.T, f *fixture) {
			c := f.h.FixedAmountCoupon(10)
			_, err := f.s.DestroyCoupon(f.h.Ctx, f.h.OrgID(), c.ID)
			mustOK(t, err)
		}, want: []webhook.EventType{webhook.EventTypeCouponDeleted}},
		// source: spec/services/coupons/terminate_service_spec.rb:21
		// source: spec/services/coupons/terminate_service_spec.rb:39
		{name: "terminated once", do: func(t *testing.T, f *fixture) {
			c := f.h.FixedAmountCoupon(10)
			for range 2 {
				_, err := f.s.TerminateCoupon(f.h.Ctx, f.h.OrgID(), c.ID)
				mustOK(t, err)
			}
		}, want: []webhook.EventType{webhook.EventTypeCouponTerminated}},
		// source: spec/services/coupons/terminate_service_spec.rb:83
		{name: "terminated on expiry", do: func(t *testing.T, f *fixture) {
			for range 2 {
				f.h.FixedAmountCoupon(10, func(c *coupon.Coupon) {
					at := f.h.Now().AddDate(0, 0, 1)
					c.Expiration, c.ExpirationAt = coupon.ExpirationTimeLimit, &at
				})
			}
			tick := f.h.Now().Add(48 * time.Hour)
			for range 2 {
				_, err := f.s.TerminateExpiredCoupons(f.h.Ctx, f.h.OrgID(), tick)
				mustOK(t, err)
			}
		}, want: []webhook.EventType{webhook.EventTypeCouponTerminated, webhook.EventTypeCouponTerminated}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			before := len(f.h.Webhooks())
			tt.do(t, f)
			got := f.h.Webhooks()[before:]
			// Keep the coupon events: fixtures may send others.
			got = slices.DeleteFunc(slices.Clone(got), func(e webhook.EventType) bool { return !strings.HasPrefix(string(e), "coupon.") })
			if !slices.Equal(got, tt.want) {
				t.Errorf("webhooks got = %v, want = %v", got, tt.want)
			}
			for _, e := range f.h.Emitted.Events()[before:] {
				if strings.HasPrefix(string(e.Type), "coupon.") && e.ObjectType != "coupon" {
					t.Errorf("object type got = %s, want = coupon", e.ObjectType)
				}
			}
		})
	}
}
