package v72

import (
	"encoding/json"

	stripev72 "github.com/stripe/stripe-go/v72"
	stripe "github.com/stripe/stripe-go/v87"
)

// Invoice parses raw as a pre-2025 ("legacy") Stripe Invoice payload and
// returns the equivalent v87 Invoice, relocating the subscription reference
// from its legacy top-level "subscription" field into the v87
// Parent.SubscriptionDetails.Subscription location.
func Invoice(raw []byte) (*stripe.Invoice, error) {
	var legacy stripev72.Invoice
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return nil, err
	}

	var inv stripe.Invoice
	if err := json.Unmarshal(raw, &inv); err != nil {
		return nil, err
	}

	if legacy.Subscription != nil {
		inv.Parent = &stripe.InvoiceParent{
			SubscriptionDetails: &stripe.InvoiceParentSubscriptionDetails{
				Subscription: &stripe.Subscription{ID: legacy.Subscription.ID},
			},
		}
	}

	return &inv, nil
}
