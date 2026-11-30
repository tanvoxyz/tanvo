package contracts

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// ContractPayload is the webhook payload and logged object of a contract
// (lago V2::ContractSerializer with its webhook expansions): the contract
// with its customer's external ID, its plan's code, its effective anchor
// and its applied rate cards.
type ContractPayload struct {
	*subscription.Subscription
	// ExternalCustomerID is the external ID of its customer.
	ExternalCustomerID string
	// PlanCode is the code of its plan; nil without one.
	PlanCode *string
	// EffectiveBillingAnchorDate is its billing anchor in the customer's
	// applicable time zone.
	EffectiveBillingAnchorDate core.Date
	// AppliedRateCards are its kept rate cards.
	AppliedRateCards []ContractRateCardPayload
}

// ContractRateCardPayload is the webhook payload and logged object of a
// rate card applied to a contract (lago
// V2::ContractAppliedRateCardSerializer): the card with its contract's
// external ID and its rate card's code. Its update logs carry its phases
// too.
type ContractRateCardPayload struct {
	*subscription.RateCard
	// ExternalContractID is the external ID of its contract.
	ExternalContractID string
	// RateCardCode is the code of its rate card.
	RateCardCode string
	// Phases are its kept phases by position, in update logs only (lago
	// SERIALIZED_INCLUDED_OBJECTS contract_rate_card).
	Phases []*catalog.RatePhase `json:",omitempty"`
}

// contractPayload returns the payload of the contract c.
//
// source: app/serializers/v2/contract_serializer.rb
func contractPayload(ctx context.Context, r port.Repos, c *subscription.Subscription) (ContractPayload, error) {
	v, err := view(ctx, r, c)
	if err != nil {
		return ContractPayload{}, err
	}
	out := ContractPayload{
		Subscription: c, ExternalCustomerID: v.Customer.ExternalID,
		EffectiveBillingAnchorDate: v.EffectiveBillingAnchorDate,
		AppliedRateCards:           make([]ContractRateCardPayload, 0, len(v.RateCards)),
	}
	if v.Plan != nil {
		out.PlanCode = &v.Plan.Code
	}
	for _, cv := range v.RateCards {
		out.AppliedRateCards = append(out.AppliedRateCards, ContractRateCardPayload{RateCard: cv.Card, ExternalContractID: c.ExternalID, RateCardCode: cv.RateCard.Code})
	}
	return out, nil
}

// contractSnapshot returns the logged attributes of the contract c, for
// the prior state of an update.
func contractSnapshot(ctx context.Context, r port.Repos, c *subscription.Subscription) (map[string]any, error) {
	payload, err := contractPayload(ctx, r, c)
	if err != nil {
		return nil, err
	}
	return auditlog.ObjectOf(payload)
}

// recordContract records the activity log a and the webhook t of the
// contract c, whose attributes before an update are before. A contract
// is its own record, so the log has no external subscription ID.
func (s *Service) recordContract(ctx context.Context, r port.Repos, a auditlog.ActivityType, t webhook.EventType, before map[string]any, c *subscription.Subscription) error {
	payload, err := contractPayload(ctx, r, c)
	if err != nil {
		return err
	}
	err = s.d.LogChange(ctx, r, kernel.Change{
		Type: a, OrganizationID: c.OrganizationID, ResourceType: auditlog.ResourceContract, ResourceID: c.ID.UUID(),
		Object: payload, Before: before, ExternalCustomerID: payload.ExternalCustomerID,
	})
	if err != nil {
		return err
	}
	return kernel.Emit(ctx, s.d, c.OrganizationID, t, string(auditlog.ResourceContract), c.ID.UUID(), payload)
}

// cardPayload returns the payload of the card of the contract c.
//
// source: app/serializers/v2/contract_applied_rate_card_serializer.rb
func cardPayload(ctx context.Context, r port.Repos, c *subscription.Subscription, card *subscription.RateCard) (ContractRateCardPayload, error) {
	rc, err := r.RateCards.Get(ctx, card.OrganizationID, card.RateCardID)
	if err != nil {
		return ContractRateCardPayload{}, fmt.Errorf("load rate card %s: %w", card.RateCardID, err)
	}
	return ContractRateCardPayload{RateCard: card, ExternalContractID: c.ExternalID, RateCardCode: rc.Code}, nil
}

// cardSnapshot returns the logged attributes of the card of the contract
// c with its phases, for the prior state of an update.
func cardSnapshot(ctx context.Context, r port.Repos, c *subscription.Subscription, card *subscription.RateCard) (map[string]any, error) {
	payload, err := cardPayload(ctx, r, c, card)
	if err != nil {
		return nil, err
	}
	if payload.Phases, err = r.ContractRateCards.ListPhases(ctx, card.OrganizationID, card.ID); err != nil {
		return nil, fmt.Errorf("list phases of %s: %w", card.ID, err)
	}
	return auditlog.ObjectOf(payload)
}

// recordCard records the activity log a and the webhook t of the card of
// the contract c; an update log carries its phases, and its prior state
// is before.
//
// source: app/services/utils/activity_log.rb:150-157
func (s *Service) recordCard(ctx context.Context, r port.Repos, a auditlog.ActivityType, t webhook.EventType, before map[string]any, c *subscription.Subscription, card *subscription.RateCard) error {
	payload, err := cardPayload(ctx, r, c, card)
	if err != nil {
		return err
	}
	logged := payload
	if a.IsUpdate() {
		if logged.Phases, err = r.ContractRateCards.ListPhases(ctx, card.OrganizationID, card.ID); err != nil {
			return fmt.Errorf("list phases of %s: %w", card.ID, err)
		}
	}
	err = s.d.LogChange(ctx, r, kernel.Change{
		Type: a, OrganizationID: card.OrganizationID, ResourceType: auditlog.ResourceContractRateCard, ResourceID: card.ID.UUID(),
		Object: logged, Before: before, CustomerID: c.CustomerID,
	})
	if err != nil {
		return err
	}
	return kernel.Emit(ctx, s.d, card.OrganizationID, t, string(auditlog.ResourceContractRateCard), card.ID.UUID(), payload)
}
