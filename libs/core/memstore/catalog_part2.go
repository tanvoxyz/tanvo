package memstore

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

// catalogPart2Data holds the tables of taxes, commitments, usage
// thresholds, features and entitlements of package catalog.
type catalogPart2Data struct {
	taxes        *table[core.TaxID, catalog.Tax]
	commitments  *table[core.CommitmentID, catalog.Commitment]
	thresholds   *table[core.UsageThresholdID, catalog.UsageThreshold]
	features     *table[core.FeatureID, catalog.Feature]
	entitlements *table[core.EntitlementID, catalog.Entitlement]
	removals     *table[core.EntitlementRemovalID, catalog.EntitlementRemoval]
}

func newCatalogPart2Data() *catalogPart2Data {
	return &catalogPart2Data{
		taxes: newTable[core.TaxID, catalog.Tax](nil),
		commitments: newTable[core.CommitmentID](func(c catalog.Commitment) catalog.Commitment {
			c.TaxIDs = slices.Clone(c.TaxIDs)
			return c
		}),
		thresholds: newTable[core.UsageThresholdID, catalog.UsageThreshold](nil),
		features: newTable[core.FeatureID](func(f catalog.Feature) catalog.Feature {
			f.Privileges = slices.Clone(f.Privileges)
			for i := range f.Privileges {
				f.Privileges[i].SelectOptions = slices.Clone(f.Privileges[i].SelectOptions)
			}
			return f
		}),
		entitlements: newTable[core.EntitlementID](func(e catalog.Entitlement) catalog.Entitlement {
			e.Values = maps.Clone(e.Values)
			return e
		}),
		removals: newTable[core.EntitlementRemovalID, catalog.EntitlementRemoval](nil),
	}
}

func (d *catalogPart2Data) snapshot() *catalogPart2Data {
	return &catalogPart2Data{
		taxes:        d.taxes.snapshot(),
		commitments:  d.commitments.snapshot(),
		thresholds:   d.thresholds.snapshot(),
		features:     d.features.snapshot(),
		entitlements: d.entitlements.snapshot(),
		removals:     d.removals.snapshot(),
	}
}

// taxRepo implements catalog.TaxRepository; st detaches deleted taxes
// from their owners.
type taxRepo struct {
	d  *catalogPart2Data
	st *state
}

func (r taxRepo) check(t *catalog.Tax) error {
	if r.d.taxes.any(func(x *catalog.Tax) bool {
		return x.ID != t.ID && x.DeletedAt == nil && x.OrganizationID == t.OrganizationID && x.Code == t.Code
	}) {
		return conflict("tax", "code")
	}
	return nil
}

func (r taxRepo) Create(_ context.Context, t *catalog.Tax) error {
	if r.d.taxes.has(t.ID) {
		return conflict("tax", "id")
	}
	if err := r.check(t); err != nil {
		return err
	}
	r.d.taxes.put(t.ID, *t)
	return nil
}

func (r taxRepo) Update(ctx context.Context, t *catalog.Tax) error {
	if _, err := r.kept(ctx, t.OrganizationID, t.ID); err != nil {
		return err
	}
	if err := r.check(t); err != nil {
		return err
	}
	r.d.taxes.put(t.ID, *t)
	return nil
}

func (r taxRepo) Discard(ctx context.Context, org core.OrganizationID, id core.TaxID, at time.Time) error {
	t, err := r.kept(ctx, org, id)
	if err != nil {
		return err
	}
	t.DeletedAt, t.UpdatedAt = &at, at
	r.d.taxes.put(id, *t)
	r.st.detachTax(id)
	return nil
}

// kept returns the kept tax id, or core.ErrNotFound.
func (r taxRepo) kept(ctx context.Context, org core.OrganizationID, id core.TaxID) (*catalog.Tax, error) {
	t, err := r.Get(ctx, org, id)
	if err != nil {
		return nil, err
	}
	if t.DeletedAt != nil {
		return nil, notFound("tax", id)
	}
	return t, nil
}

func (r taxRepo) Get(_ context.Context, org core.OrganizationID, id core.TaxID) (*catalog.Tax, error) {
	t, ok := r.d.taxes.get(id)
	if !ok || t.OrganizationID != org {
		return nil, notFound("tax", id)
	}
	return t, nil
}

func (r taxRepo) GetByCode(_ context.Context, org core.OrganizationID, code string) (*catalog.Tax, error) {
	t, ok := r.d.taxes.first(func(x *catalog.Tax) bool {
		return x.OrganizationID == org && x.DeletedAt == nil && x.Code == code
	})
	if !ok {
		return nil, notFound("tax", stringer(code))
	}
	return t, nil
}

func (r taxRepo) ListByCodes(ctx context.Context, org core.OrganizationID, codes []string) ([]*catalog.Tax, error) {
	out := make([]*catalog.Tax, 0, len(codes))
	for _, c := range codes {
		t, err := r.GetByCode(ctx, org, c)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (r taxRepo) ListByIDs(ctx context.Context, org core.OrganizationID, ids []core.TaxID) ([]*catalog.Tax, error) {
	out := make([]*catalog.Tax, 0, len(ids))
	for _, id := range ids {
		t, err := r.kept(ctx, org, id)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (r taxRepo) List(_ context.Context, org core.OrganizationID, f catalog.TaxFilter, page core.PageRequest) (core.Page[*catalog.Tax], error) {
	if !f.Order.Valid() {
		return core.Page[*catalog.Tax]{}, fmt.Errorf("list taxes: %w: order", core.ErrInvalidValue)
	}
	var applied []core.TaxID
	if be, ok := r.st.organization.billingEntities.first(func(b *organization.BillingEntity) bool {
		return b.OrganizationID == org && b.IsDefault
	}); ok {
		applied = be.TaxIDs
	}
	rows := r.d.taxes.find(func(x *catalog.Tax) bool {
		return x.OrganizationID == org && x.DeletedAt == nil && (f.AutoGenerated == nil || x.AutoGenerated == *f.AutoGenerated) &&
			(f.AppliedToOrganization == nil || slices.Contains(applied, x.ID) == *f.AppliedToOrganization) &&
			matchesNameOrCode(f.Search, x.Name, x.Code)
	})
	rows = createdWithin(rows, page.Created, func(x *catalog.Tax) time.Time { return x.CreatedAt })
	if f.Order == core.OrderRecent {
		return paginateByName(rows, func(t *catalog.Tax) nameKey { return nameKey{t.Name, t.CreatedAt, t.ID.UUID()} }, page)
	}
	return paginate(rows, func(t *catalog.Tax) core.TaxID { return t.ID }, page)
}

// commitmentRepo implements catalog.CommitmentRepository.
type commitmentRepo struct{ d *catalogPart2Data }

func (r commitmentRepo) check(c *catalog.Commitment) error {
	if r.d.commitments.any(func(x *catalog.Commitment) bool {
		return x.ID != c.ID && x.OrganizationID == c.OrganizationID && x.PlanID == c.PlanID && x.CommitmentType == c.CommitmentType
	}) {
		return conflict("commitment", "commitment_type")
	}
	return nil
}

func (r commitmentRepo) Create(_ context.Context, c *catalog.Commitment) error {
	if r.d.commitments.has(c.ID) {
		return conflict("commitment", "id")
	}
	if err := r.check(c); err != nil {
		return err
	}
	r.d.commitments.put(c.ID, *c)
	return nil
}

func (r commitmentRepo) Update(ctx context.Context, c *catalog.Commitment) error {
	if _, err := r.Get(ctx, c.OrganizationID, c.ID); err != nil {
		return err
	}
	if err := r.check(c); err != nil {
		return err
	}
	r.d.commitments.put(c.ID, *c)
	return nil
}

func (r commitmentRepo) Delete(ctx context.Context, org core.OrganizationID, id core.CommitmentID) error {
	if _, err := r.Get(ctx, org, id); err != nil {
		return err
	}
	r.d.commitments.del(id)
	return nil
}

func (r commitmentRepo) Get(_ context.Context, org core.OrganizationID, id core.CommitmentID) (*catalog.Commitment, error) {
	c, ok := r.d.commitments.get(id)
	if !ok || c.OrganizationID != org {
		return nil, notFound("commitment", id)
	}
	return c, nil
}

func (r commitmentRepo) GetByPlan(_ context.Context, org core.OrganizationID, plan core.PlanID, t catalog.CommitmentType) (*catalog.Commitment, error) {
	c, ok := r.d.commitments.first(func(x *catalog.Commitment) bool {
		return x.OrganizationID == org && x.PlanID == plan && x.CommitmentType == t
	})
	if !ok {
		return nil, notFound("commitment", plan)
	}
	return c, nil
}

func (r commitmentRepo) ListByPlan(_ context.Context, org core.OrganizationID, plan core.PlanID) ([]*catalog.Commitment, error) {
	return r.d.commitments.find(func(x *catalog.Commitment) bool { return x.OrganizationID == org && x.PlanID == plan }), nil
}

// usageThresholdRepo implements catalog.UsageThresholdRepository.
type usageThresholdRepo struct{ d *catalogPart2Data }

func (r usageThresholdRepo) check(u *catalog.UsageThreshold) error {
	if r.d.thresholds.any(func(x *catalog.UsageThreshold) bool {
		return x.ID != u.ID && x.DeletedAt == nil && x.OrganizationID == u.OrganizationID && x.PlanID == u.PlanID &&
			x.SubscriptionID == u.SubscriptionID && x.Recurring == u.Recurring && (u.Recurring || x.Amount == u.Amount)
	}) {
		return conflict("usage_threshold", "amount")
	}
	return nil
}

func (r usageThresholdRepo) Create(_ context.Context, u *catalog.UsageThreshold) error {
	if r.d.thresholds.has(u.ID) {
		return conflict("usage_threshold", "id")
	}
	if err := r.check(u); err != nil {
		return err
	}
	r.d.thresholds.put(u.ID, *u)
	return nil
}

func (r usageThresholdRepo) Update(ctx context.Context, u *catalog.UsageThreshold) error {
	if cur, err := r.Get(ctx, u.OrganizationID, u.ID); err != nil {
		return err
	} else if cur.DeletedAt != nil {
		return notFound("usage_threshold", u.ID)
	}
	if err := r.check(u); err != nil {
		return err
	}
	r.d.thresholds.put(u.ID, *u)
	return nil
}

func (r usageThresholdRepo) Discard(ctx context.Context, org core.OrganizationID, id core.UsageThresholdID, at time.Time) error {
	u, err := r.Get(ctx, org, id)
	if err != nil {
		return err
	}
	if u.DeletedAt != nil {
		return notFound("usage_threshold", id)
	}
	u.DeletedAt, u.UpdatedAt = &at, at
	r.d.thresholds.put(id, *u)
	return nil
}

func (r usageThresholdRepo) Get(_ context.Context, org core.OrganizationID, id core.UsageThresholdID) (*catalog.UsageThreshold, error) {
	u, ok := r.d.thresholds.get(id)
	if !ok || u.OrganizationID != org {
		return nil, notFound("usage_threshold", id)
	}
	return u, nil
}

func (r usageThresholdRepo) list(pred func(*catalog.UsageThreshold) bool) []*catalog.UsageThreshold {
	rows := r.d.thresholds.find(pred)
	slices.SortStableFunc(rows, func(a, b *catalog.UsageThreshold) int {
		if a.Recurring != b.Recurring {
			if a.Recurring {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Amount, b.Amount)
	})
	return rows
}

func (r usageThresholdRepo) ListByPlan(_ context.Context, org core.OrganizationID, plan core.PlanID) ([]*catalog.UsageThreshold, error) {
	return r.list(func(x *catalog.UsageThreshold) bool {
		return x.OrganizationID == org && x.DeletedAt == nil && x.PlanID == plan && !plan.IsZero()
	}), nil
}

func (r usageThresholdRepo) ListBySubscription(_ context.Context, org core.OrganizationID, sub core.SubscriptionID) ([]*catalog.UsageThreshold, error) {
	return r.list(func(x *catalog.UsageThreshold) bool {
		return x.OrganizationID == org && x.DeletedAt == nil && x.SubscriptionID == sub && !sub.IsZero()
	}), nil
}

// featureRepo implements catalog.FeatureRepository. A stored feature
// holds its discarded privileges too; reads return kept ones only.
type featureRepo struct{ d *catalogPart2Data }

func (r featureRepo) check(f *catalog.Feature) error {
	if r.d.features.any(func(x *catalog.Feature) bool {
		return x.ID != f.ID && x.DeletedAt == nil && x.OrganizationID == f.OrganizationID && x.Code == f.Code
	}) {
		return conflict("feature", "code")
	}
	seen := map[string]bool{}
	for _, p := range f.Privileges {
		if seen[p.Code] {
			return conflict("privilege", "code")
		}
		seen[p.Code] = true
	}
	return nil
}

// keptFeature returns f with its kept privileges only.
func keptFeature(f *catalog.Feature) *catalog.Feature {
	f.Privileges = slices.DeleteFunc(f.Privileges, func(p catalog.Privilege) bool { return p.DeletedAt != nil })
	return f
}

func (r featureRepo) Create(_ context.Context, f *catalog.Feature) error {
	if r.d.features.has(f.ID) {
		return conflict("feature", "id")
	}
	if err := r.check(f); err != nil {
		return err
	}
	c := *f
	c.DeletedAt = nil
	c.Privileges = slices.Clone(f.Privileges)
	for i := range c.Privileges {
		c.Privileges[i].DeletedAt = nil
	}
	r.d.features.put(f.ID, c)
	return nil
}

func (r featureRepo) Update(_ context.Context, f *catalog.Feature) error {
	old, ok := r.d.features.get(f.ID)
	if !ok || old.OrganizationID != f.OrganizationID || old.DeletedAt != nil {
		return notFound("feature", f.ID)
	}
	if err := r.check(f); err != nil {
		return err
	}
	at := f.UpdatedAt.UTC()
	in := make(map[string]bool, len(f.Privileges))
	for _, p := range f.Privileges {
		in[p.Code] = true
	}
	ids := make(map[string]core.PrivilegeID, len(old.Privileges))
	var discarded []catalog.Privilege
	var removed []string
	for _, p := range old.Privileges {
		switch {
		case p.DeletedAt != nil:
			discarded = append(discarded, p)
		case in[p.Code]:
			ids[p.Code] = p.ID
		default:
			p.DeletedAt = &at
			discarded = append(discarded, p)
			removed = append(removed, p.Code)
		}
	}
	c := *f
	c.DeletedAt = nil
	c.Privileges = make([]catalog.Privilege, 0, len(f.Privileges)+len(discarded))
	for i, p := range f.Privileges {
		if id, ok := ids[p.Code]; ok {
			f.Privileges[i].ID, p.ID = id, id
		}
		p.DeletedAt = nil
		c.Privileges = append(c.Privileges, p)
	}
	c.Privileges = append(c.Privileges, discarded...)
	r.d.features.put(f.ID, c)
	if len(removed) > 0 {
		// The values of the discarded privileges go from the feature's
		// kept entitlements, as in the store.
		for _, e := range r.d.entitlements.find(func(x *catalog.Entitlement) bool {
			return x.OrganizationID == f.OrganizationID && x.FeatureID == f.ID && x.DeletedAt == nil
		}) {
			for _, code := range removed {
				delete(e.Values, code)
			}
			r.d.entitlements.put(e.ID, *e)
		}
	}
	return nil
}

func (r featureRepo) Discard(_ context.Context, org core.OrganizationID, id core.FeatureID, at time.Time) error {
	f, ok := r.d.features.get(id)
	if !ok || f.OrganizationID != org || f.DeletedAt != nil {
		return notFound("feature", id)
	}
	at = at.UTC()
	f.DeletedAt, f.UpdatedAt = &at, at
	for i := range f.Privileges {
		if f.Privileges[i].DeletedAt == nil {
			f.Privileges[i].DeletedAt = &at
		}
	}
	r.d.features.put(id, *f)
	return nil
}

func (r featureRepo) Get(_ context.Context, org core.OrganizationID, id core.FeatureID) (*catalog.Feature, error) {
	f, ok := r.d.features.get(id)
	if !ok || f.OrganizationID != org || f.DeletedAt != nil {
		return nil, notFound("feature", id)
	}
	return keptFeature(f), nil
}

func (r featureRepo) GetByCode(_ context.Context, org core.OrganizationID, code string) (*catalog.Feature, error) {
	f, ok := r.d.features.first(func(x *catalog.Feature) bool {
		return x.OrganizationID == org && x.Code == code && x.DeletedAt == nil
	})
	if !ok {
		return nil, notFound("feature", stringer(code))
	}
	return keptFeature(f), nil
}

func (r featureRepo) ListByIDs(ctx context.Context, org core.OrganizationID, ids []core.FeatureID) ([]*catalog.Feature, error) {
	out := make([]*catalog.Feature, 0, len(ids))
	for _, id := range ids {
		f, err := r.Get(ctx, org, id)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func (r featureRepo) List(_ context.Context, org core.OrganizationID, f catalog.FeatureListFilter, page core.PageRequest) (core.Page[*catalog.Feature], error) {
	if !f.Order.Valid() {
		return core.Page[*catalog.Feature]{}, fmt.Errorf("list features: %w: order", core.ErrInvalidValue)
	}
	search := strings.ToLower(core.SearchTerm(f.Search))
	rows := r.d.features.find(func(x *catalog.Feature) bool {
		if x.OrganizationID != org || x.DeletedAt != nil {
			return false
		}
		return search == "" || strings.Contains(strings.ToLower(x.Code), search) ||
			x.Name != nil && strings.Contains(strings.ToLower(*x.Name), search) ||
			x.Description != nil && strings.Contains(strings.ToLower(*x.Description), search)
	})
	for _, f := range rows {
		keptFeature(f)
	}
	if f.Order == core.OrderRecent {
		return paginateRecent(rows, func(f *catalog.Feature) (time.Time, uuid.UUID) { return f.CreatedAt, f.ID.UUID() }, page)
	}
	return paginate(rows, func(f *catalog.Feature) core.FeatureID { return f.ID }, page)
}

// entitlementRepo implements catalog.EntitlementRepository.
type entitlementRepo struct{ d *catalogPart2Data }

func (r entitlementRepo) check(e *catalog.Entitlement) error {
	if r.d.entitlements.any(func(x *catalog.Entitlement) bool {
		return x.ID != e.ID && x.DeletedAt == nil && x.OrganizationID == e.OrganizationID && x.FeatureID == e.FeatureID &&
			x.PlanID == e.PlanID && x.SubscriptionID == e.SubscriptionID
	}) {
		return conflict("entitlement", "feature_id")
	}
	return nil
}

func (r entitlementRepo) Create(_ context.Context, e *catalog.Entitlement) error {
	if r.d.entitlements.has(e.ID) {
		return conflict("entitlement", "id")
	}
	if err := r.check(e); err != nil {
		return err
	}
	c := *e
	c.DeletedAt = nil
	r.d.entitlements.put(e.ID, c)
	return nil
}

func (r entitlementRepo) Update(ctx context.Context, e *catalog.Entitlement) error {
	if _, err := r.Get(ctx, e.OrganizationID, e.ID); err != nil {
		return err
	}
	if err := r.check(e); err != nil {
		return err
	}
	c := *e
	c.DeletedAt = nil
	r.d.entitlements.put(e.ID, c)
	return nil
}

func (r entitlementRepo) Discard(ctx context.Context, org core.OrganizationID, id core.EntitlementID, at time.Time) error {
	e, err := r.Get(ctx, org, id)
	if err != nil {
		return err
	}
	r.discard(e, at)
	return nil
}

func (r entitlementRepo) DiscardByFeature(_ context.Context, org core.OrganizationID, feature core.FeatureID, at time.Time) (int, error) {
	kept := r.d.entitlements.find(func(x *catalog.Entitlement) bool {
		return x.OrganizationID == org && x.FeatureID == feature && x.DeletedAt == nil
	})
	for _, e := range kept {
		r.discard(e, at)
	}
	return len(kept), nil
}

// discard stores e discarded at at.
func (r entitlementRepo) discard(e *catalog.Entitlement, at time.Time) {
	at = at.UTC()
	e.DeletedAt, e.UpdatedAt = &at, at
	r.d.entitlements.put(e.ID, *e)
}

func (r entitlementRepo) Get(_ context.Context, org core.OrganizationID, id core.EntitlementID) (*catalog.Entitlement, error) {
	e, ok := r.d.entitlements.get(id)
	if !ok || e.OrganizationID != org || e.DeletedAt != nil {
		return nil, notFound("entitlement", id)
	}
	return e, nil
}

func (r entitlementRepo) ListByPlan(_ context.Context, org core.OrganizationID, plan core.PlanID) ([]*catalog.Entitlement, error) {
	return r.d.entitlements.find(func(x *catalog.Entitlement) bool {
		return x.OrganizationID == org && x.PlanID == plan && !plan.IsZero() && x.DeletedAt == nil
	}), nil
}

func (r entitlementRepo) ListBySubscription(_ context.Context, org core.OrganizationID, sub core.SubscriptionID) ([]*catalog.Entitlement, error) {
	return r.d.entitlements.find(func(x *catalog.Entitlement) bool {
		return x.OrganizationID == org && x.SubscriptionID == sub && !sub.IsZero() && x.DeletedAt == nil
	}), nil
}

func (r entitlementRepo) ListByFeature(_ context.Context, org core.OrganizationID, feature core.FeatureID) ([]*catalog.Entitlement, error) {
	return r.d.entitlements.find(func(x *catalog.Entitlement) bool {
		return x.OrganizationID == org && x.FeatureID == feature && x.DeletedAt == nil
	}), nil
}

func (r entitlementRepo) CreateRemoval(_ context.Context, rm *catalog.EntitlementRemoval) error {
	if r.d.removals.has(rm.ID) || r.d.removals.any(func(x *catalog.EntitlementRemoval) bool {
		return x.OrganizationID == rm.OrganizationID && x.SubscriptionID == rm.SubscriptionID &&
			x.FeatureID == rm.FeatureID && x.PrivilegeCode == rm.PrivilegeCode
	}) {
		return conflict("entitlement_removal", "feature_id")
	}
	r.d.removals.put(rm.ID, *rm)
	return nil
}

func (r entitlementRepo) DeleteRemoval(_ context.Context, org core.OrganizationID, id core.EntitlementRemovalID) error {
	rm, ok := r.d.removals.get(id)
	if !ok || rm.OrganizationID != org {
		return notFound("entitlement_removal", id)
	}
	r.d.removals.del(id)
	return nil
}

func (r entitlementRepo) ListRemovalsBySubscription(_ context.Context, org core.OrganizationID, sub core.SubscriptionID) ([]*catalog.EntitlementRemoval, error) {
	return r.d.removals.find(func(x *catalog.EntitlementRemoval) bool {
		return x.OrganizationID == org && x.SubscriptionID == sub
	}), nil
}

var (
	_ catalog.TaxRepository            = taxRepo{}
	_ catalog.CommitmentRepository     = commitmentRepo{}
	_ catalog.UsageThresholdRepository = usageThresholdRepo{}
	_ catalog.FeatureRepository        = featureRepo{}
	_ catalog.EntitlementRepository    = entitlementRepo{}
)
