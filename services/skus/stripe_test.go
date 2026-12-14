package skus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	uuid "github.com/satori/go.uuid"
	should "github.com/stretchr/testify/assert"
	must "github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v87"
)

func TestParseStripeNotification(t *testing.T) {
	// The fixtures in testdata/ reflect the shape of Stripe webhook payloads
	// sent at API version 2026-11-18.endive, which is the version pinned by
	// stripe-go v87 and the version configured on the webhook endpoint.
	//
	// This test checks that parseStripeNotification can extract everything
	// the service needs from each of the supported event types.
	t.Run("invoice_paid", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "stripe_invoice_paid.json"))
		must.NoError(t, err)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		should.Equal(t, "invoice.paid", string(event.Type))

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", ntf.invoice.Parent.SubscriptionDetails.Subscription.ID)

		must.Equal(t, 1, len(ntf.invoice.Lines.Data))

		sub := ntf.invoice.Lines.Data[0]

		should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", sub.Subscription.ID)
		should.Equal(t, "f0eb952b-90df-4fd3-b079-c4ea1effb38d", sub.Metadata["orderID"])

		{
			sub, err := ntf.subID()
			must.NoError(t, err)

			should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", sub)
		}

		oid, err := ntf.orderID()
		must.NoError(t, err)

		should.True(t, uuid.Equal(uuid.FromStringOrNil("f0eb952b-90df-4fd3-b079-c4ea1effb38d"), oid))

		must.True(t, sub.Period != nil)
		should.Equal(t, int64(1720163778), sub.Period.Start)
		should.Equal(t, time.Date(2024, time.July, 5, 07, 16, 18, 0, time.UTC), time.Unix(sub.Period.Start, 0).UTC())

		should.Equal(t, int64(1720768578), sub.Period.End)
		should.Equal(t, time.Date(2024, time.July, 12, 07, 16, 18, 0, time.UTC), time.Unix(sub.Period.End, 0).UTC())
	})

	t.Run("invoice_payment_failed", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "stripe_invoice_payment_failed.json"))
		must.NoError(t, err)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		should.Equal(t, "invoice.payment_failed", string(event.Type))

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", ntf.invoice.Parent.SubscriptionDetails.Subscription.ID)

		must.Equal(t, 1, len(ntf.invoice.Lines.Data))

		sub := ntf.invoice.Lines.Data[0]

		should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", sub.Subscription.ID)
		should.Equal(t, "f0eb952b-90df-4fd3-b079-c4ea1effb38d", sub.Metadata["orderID"])

		{
			sub, err := ntf.subID()
			must.NoError(t, err)

			should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", sub)
		}

		oid, err := ntf.orderID()
		must.NoError(t, err)

		should.True(t, uuid.Equal(uuid.FromStringOrNil("f0eb952b-90df-4fd3-b079-c4ea1effb38d"), oid))
	})

	t.Run("customer_subscription_deleted", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "stripe_sub_deleted.json"))
		must.NoError(t, err)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		should.Equal(t, "customer.subscription.deleted", string(event.Type))

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		should.Equal(t, "sub_1PZ6NTBSm1mtrN9nhOEgB0jm", ntf.sub.ID)
		should.Equal(t, "f0eb952b-90df-4fd3-b079-c4ea1effb38d", ntf.sub.Metadata["orderID"])
	})

	t.Run("payment_intent_succeeded", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "stripe_payment_intent_succeeded.json"))
		must.NoError(t, err)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		should.Equal(t, "payment_intent.succeeded", string(event.Type))

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		should.Equal(t, "payment-intent-id", ntf.paymentIntent.ID)
		should.Equal(t, "ece7f0e8-f13b-4358-871f-2a330fb85fd4", ntf.paymentIntent.Metadata["orderID"])
		should.Equal(t, time.Date(2026, time.January, 20, 0, 0, 0, 0, time.UTC).Unix(), ntf.paymentIntent.Created)
	})

	t.Run("customer.subscription.updated", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "stripe_customer_subscription_updated.json"))
		must.NoError(t, err)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		must.Equal(t, "customer.subscription.updated", string(event.Type))

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		should.Equal(t, "80171044-45ad-4c47-a222-64f67703b331", ntf.sub.Metadata["orderID"])
		should.Equal(t, stripe.SubscriptionStatusIncompleteExpired, ntf.sub.Status)
	})

	// Prior to 2025, Stripe webhook endpoints could be pinned to API versions predating
	// the yyyy-MM-dd.train scheme (e.g. "2022-11-15"). Invoices sent at those versions
	// reference the subscription via a top-level "subscription" field rather than
	// "parent.subscription_details.subscription". These cases check that such events are
	// routed through xstripe/v72 and still yield a usable *stripe.Invoice.
	t.Run("invoice_paid_legacy_api_version_bare_id", func(t *testing.T) {
		raw := []byte(`{
			"id": "evt_1",
			"object": "event",
			"api_version": "2022-11-15",
			"type": "invoice.paid",
			"data": {
				"object": {
					"id": "in_1",
					"object": "invoice",
					"subscription": "sub_legacy_id",
					"lines": {"data": [{"metadata": {"orderID": "f0eb952b-90df-4fd3-b079-c4ea1effb38d"}}]}
				}
			}
		}`)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		subID, err := ntf.subID()
		must.NoError(t, err)

		should.Equal(t, "sub_legacy_id", subID)
	})

	t.Run("invoice_paid_legacy_api_version_expanded_subscription", func(t *testing.T) {
		raw := []byte(`{
			"id": "evt_1",
			"object": "event",
			"api_version": "2022-11-15",
			"type": "invoice.paid",
			"data": {
				"object": {
					"id": "in_1",
					"object": "invoice",
					"subscription": {"id": "sub_legacy_id", "object": "subscription"}
				}
			}
		}`)

		event := &stripe.Event{}

		{
			err := json.Unmarshal(raw, event)
			must.NoError(t, err)
		}

		ntf, err := parseStripeNotification(event)
		must.NoError(t, err)

		subID, err := ntf.subID()
		must.NoError(t, err)

		should.Equal(t, "sub_legacy_id", subID)
	})
}

func TestIsLegacyAPIVersion(t *testing.T) {
	type tcGiven struct {
		apiVersion string
	}

	type tcExpected struct {
		legacy bool
	}

	type testCase struct {
		name  string
		given tcGiven
		exp   tcExpected
	}

	tests := []testCase{
		{
			name:  "current_train",
			given: tcGiven{apiVersion: stripe.APIVersion},
			exp:   tcExpected{legacy: false},
		},

		{
			name:  "legacy_pre_release_train",
			given: tcGiven{apiVersion: "2022-11-15"},
			exp:   tcExpected{legacy: true},
		},

		{
			name:  "different_dated_train",
			given: tcGiven{apiVersion: "2025-01-01.foo"},
			exp:   tcExpected{legacy: true},
		},

		{
			name:  "empty",
			given: tcGiven{apiVersion: ""},
			exp:   tcExpected{legacy: true},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := isLegacyAPIVersion(tc.given.apiVersion)

			should.Equal(t, tc.exp.legacy, actual)
		})
	}
}

func TestStripeNotification_shouldProcess_meteredProduct(t *testing.T) {
	tests := []struct {
		name  string
		given *stripe.Event
	}{
		{
			name: "invoice_paid",
			given: &stripe.Event{
				Type: "invoice.paid",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"lines":{"data":[{"metadata":{"metered_product_id":"ai_usage_credits_prepaid"}}]}}`),
				},
			},
		},

		{
			name: "invoice_payment_failed",
			given: &stripe.Event{
				Type: "invoice.payment_failed",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"lines":{"data":[{"metadata":{"metered_product_id":"ai_usage_credits_prepaid"}}]}}`),
				},
			},
		},

		{
			name: "customer_subscription_deleted",
			given: &stripe.Event{
				Type: "customer.subscription.deleted",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"metadata":{"metered_product_id":"ai_usage_credits_prepaid"}}`),
				},
			},
		},

		{
			name: "customer_subscription_updated",
			given: &stripe.Event{
				Type: "customer.subscription.updated",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"metadata":{"metered_product_id":"ai_usage_credits_prepaid"}}`),
				},
			},
		},

		{
			name: "payment_intent_succeeded",
			given: &stripe.Event{
				Type: "payment_intent.succeeded",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"metadata":{"metered_product_id":"ai_usage_credits_prepaid"}}`),
				},
			},
		},

		{
			name: "any_metered_product_id",
			given: &stripe.Event{
				Type: "payment_intent.succeeded",
				Data: &stripe.EventData{
					Raw: json.RawMessage(`{"metadata":{"metered_product_id":"something_else"}}`),
				},
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			ntf, err := parseStripeNotification(tc.given)
			must.NoError(t, err)

			should.False(t, ntf.shouldProcess())
		})
	}
}

func TestStripeNotification_isMeteredProduct(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name:  "no_fields",
			given: &stripeNotification{},
		},

		{
			name: "invoice_no_lines",
			given: &stripeNotification{
				invoice: &stripe.Invoice{},
			},
		},

		{
			name: "invoice_empty_lines",
			given: &stripeNotification{
				invoice: &stripe.Invoice{Lines: &stripe.InvoiceLineItemList{}},
			},
		},

		{
			name: "invoice_no_metered_product_id",
			given: &stripeNotification{
				invoice: &stripe.Invoice{Lines: &stripe.InvoiceLineItemList{
					Data: []*stripe.InvoiceLineItem{
						{Metadata: map[string]string{"orderID": "f0eb952b-90df-4fd3-b079-c4ea1effb38d"}},
					},
				}},
			},
		},

		{
			name: "invoice_metered_product_id",
			given: &stripeNotification{
				invoice: &stripe.Invoice{Lines: &stripe.InvoiceLineItemList{
					Data: []*stripe.InvoiceLineItem{
						{Metadata: map[string]string{"metered_product_id": "ai_usage_credits_prepaid"}},
					},
				}},
			},
			exp: true,
		},

		{
			name: "sub_no_metered_product_id",
			given: &stripeNotification{
				sub: &stripe.Subscription{Metadata: map[string]string{"orderID": "f0eb952b-90df-4fd3-b079-c4ea1effb38d"}},
			},
		},

		{
			name: "sub_metered_product_id",
			given: &stripeNotification{
				sub: &stripe.Subscription{Metadata: map[string]string{"metered_product_id": "ai_usage_credits_prepaid"}},
			},
			exp: true,
		},

		{
			name: "payment_intent_no_metered_product_id",
			given: &stripeNotification{
				paymentIntent: &stripe.PaymentIntent{Metadata: map[string]string{"orderID": "f0eb952b-90df-4fd3-b079-c4ea1effb38d"}},
			},
		},

		{
			name: "payment_intent_metered_product_id",
			given: &stripeNotification{
				paymentIntent: &stripe.PaymentIntent{Metadata: map[string]string{"metered_product_id": "ai_usage_credits_prepaid"}},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.isMeteredProduct()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldProcess(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "renew",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: true,
		},

		{
			name: "cancel",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{},
			},
			exp: true,
		},

		{
			name: "record_payment_failure",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.payment_failed"},
				invoice: &stripe.Invoice{},
			},
			exp: true,
		},

		{
			name: "activate_perpetual_license",
			given: &stripeNotification{
				raw:           &stripe.Event{Type: "payment_intent.succeeded"},
				paymentIntent: &stripe.PaymentIntent{},
			},
			exp: true,
		},

		{
			name: "expire_incomplete_payment",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.updated"},
				sub: &stripe.Subscription{Status: stripe.SubscriptionStatusIncompleteExpired},
			},
			exp: true,
		},

		{
			name: "skip",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.updated"},
				invoice: &stripe.Invoice{},
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldProcess()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldRenew(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_invoice_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
			},
		},

		{
			name: "invoice_wrong_type",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "something_else"},
				invoice: &stripe.Invoice{},
			},
		},

		{
			name: "no_invoice_correct_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
			},
		},

		{
			name: "renew",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: true,
		},

		{
			name: "guest_checkout_session_excluded",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Metadata:      map[string]string{"checkout_type": "guest"},
					BillingReason: stripe.InvoiceBillingReasonSubscriptionCreate,
				},
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldRenew()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_isGuestCheckoutSession(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_invoice",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
			},
		},

		{
			name: "wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.updated"},
				invoice: &stripe.Invoice{
					Metadata:      map[string]string{"checkout_type": "guest"},
					BillingReason: stripe.InvoiceBillingReasonSubscriptionCreate,
				},
			},
		},

		{
			name: "not_guest_metadata",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					BillingReason: stripe.InvoiceBillingReasonSubscriptionCreate,
				},
			},
		},

		{
			name: "not_subscription_create",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Metadata:      map[string]string{"checkout_type": "guest"},
					BillingReason: stripe.InvoiceBillingReasonSubscriptionCycle,
				},
			},
		},

		{
			name: "guest_checkout_session",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Metadata:      map[string]string{"checkout_type": "guest"},
					BillingReason: stripe.InvoiceBillingReasonSubscriptionCreate,
				},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.isGuestCheckoutSession()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldCancel(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_sub_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
			},
		},

		{
			name: "sub_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
				sub: &stripe.Subscription{},
			},
		},

		{
			name: "no_sub_correct_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
			},
		},

		{
			name: "cancel",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldCancel()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldRecordPayFailure(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_invoice_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
			},
		},

		{
			name: "invoice_wrong_type",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "something_else"},
				invoice: &stripe.Invoice{},
			},
		},

		{
			name: "no_invoice_correct_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.payment_failed"},
			},
		},

		{
			name: "renew",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.payment_failed"},
				invoice: &stripe.Invoice{},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldRecordPayFailure()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldActivatePL(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_payment_intent_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
			},
		},

		{
			name: "payment_intent_wrong_type",
			given: &stripeNotification{
				raw:           &stripe.Event{Type: "something_else"},
				paymentIntent: &stripe.PaymentIntent{},
			},
		},

		{
			name: "no_payment_intent_correct_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "payment_intent.succeeded"},
			},
		},

		{
			name: "activate_pl",
			given: &stripeNotification{
				raw:           &stripe.Event{Type: "payment_intent.succeeded"},
				paymentIntent: &stripe.PaymentIntent{},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldActivatePL()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_ntfType(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   string
	}{
		{
			name: "invoice_paid",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
			},
			exp: "invoice.paid",
		},

		{
			name: "customer_subscription_deleted",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
			},
			exp: "customer.subscription.deleted",
		},

		{
			name: "invoice_payment_failed",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.payment_failed"},
			},
			exp: "invoice.payment_failed",
		},

		{
			name: "payment_intent_succeeded",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "payment_intent.succeeded"},
			},
			exp: "payment_intent.succeeded",
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.ntfType()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_shouldExpireIncompletePayment(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   bool
	}{
		{
			name: "no_sub_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
			},
		},

		{
			name: "sub_wrong_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "something_else"},
				sub: &stripe.Subscription{},
			},
		},

		{
			name: "no_sub_correct_type",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.updated"},
			},
		},

		{
			name: "sub_status_not_incomplete_expired",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.updated"},
				sub: &stripe.Subscription{Status: "paid"},
			},
		},

		{
			name: "expire_incomplete_payment",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.updated"},
				sub: &stripe.Subscription{Status: stripe.SubscriptionStatusIncompleteExpired},
			},
			exp: true,
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.shouldExpireIncompletePayment()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_ntfSubType(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   string
	}{
		{
			name: "invoice",
			given: &stripeNotification{
				invoice: &stripe.Invoice{},
			},
			exp: "invoice",
		},

		{
			name: "subscription",
			given: &stripeNotification{
				sub: &stripe.Subscription{},
			},
			exp: "subscription",
		},

		{
			name: "payment_intent",
			given: &stripeNotification{
				paymentIntent: &stripe.PaymentIntent{},
			},
			exp: "payment_intent",
		},

		{
			name: "unknown_both",
			given: &stripeNotification{
				invoice: &stripe.Invoice{},
				sub:     &stripe.Subscription{},
			},
			exp: "unknown",
		},

		{
			name:  "unknown_neither",
			given: &stripeNotification{},
			exp:   "unknown",
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.ntfSubType()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_effect(t *testing.T) {
	tests := []struct {
		name  string
		given *stripeNotification
		exp   string
	}{
		{
			name: "renew",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: "renew",
		},

		{
			name: "cancel",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{},
			},
			exp: "cancel",
		},

		{
			name: "record_payment_failure",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.payment_failed"},
				invoice: &stripe.Invoice{},
			},
			exp: "record_payment_failure",
		},

		{
			name: "activate_perpetual_license",
			given: &stripeNotification{
				raw:           &stripe.Event{Type: "payment_intent.succeeded"},
				paymentIntent: &stripe.PaymentIntent{},
			},
			exp: "activate_perpetual_license",
		},

		{
			name: "expire_incomplete_payment",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.updated"},
				sub: &stripe.Subscription{Status: stripe.SubscriptionStatusIncompleteExpired},
			},
			exp: "expire_incomplete_payment",
		},

		{
			name: "skip",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.updated"},
				invoice: &stripe.Invoice{},
			},
			exp: "skip",
		},

		{
			name: "skip_metered_product",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{Lines: &stripe.InvoiceLineItemList{
					Data: []*stripe.InvoiceLineItem{
						{Metadata: map[string]string{"metered_product_id": "ai_usage_credits_prepaid"}},
					},
				}},
			},
			exp: "skip_metered_product",
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual := tc.given.effect()
			should.Equal(t, tc.exp, actual)
		})
	}
}

func TestStripeNotification_subID(t *testing.T) {
	type tcExpected struct {
		val string
		err error
	}

	type testCase struct {
		name  string
		given *stripeNotification
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "invoice_no_parent",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceSub,
			},
		},

		{
			name: "invoice_no_subscription_details",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Parent: &stripe.InvoiceParent{},
				},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceSub,
			},
		},

		{
			name: "invoice_no_subscription",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Parent: &stripe.InvoiceParent{
						SubscriptionDetails: &stripe.InvoiceParentSubscriptionDetails{},
					},
				},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceSub,
			},
		},

		{
			name: "invoice_sub",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Parent: &stripe.InvoiceParent{
						SubscriptionDetails: &stripe.InvoiceParentSubscriptionDetails{
							Subscription: &stripe.Subscription{ID: "sub_id"},
						},
					},
				},
			},
			exp: tcExpected{
				val: "sub_id",
			},
		},

		{
			name: "sub",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{ID: "sub_id"},
			},
			exp: tcExpected{
				val: "sub_id",
			},
		},

		{
			name: "unsupported",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "unsupported"},
			},
			exp: tcExpected{
				err: errStripeUnsupportedEvent,
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.subID()
			must.Equal(t, tc.exp.err, err)

			should.Equal(t, tc.exp.val, actual)
		})
	}
}

func TestStripeNotification_orderID(t *testing.T) {
	type tcExpected struct {
		val uuid.UUID
		err error
	}

	type testCase struct {
		name  string
		given *stripeNotification
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "invoice_no_lines",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: tcExpected{
				val: uuid.Nil,
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "invoice_no_empty_lintes",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{},
				},
			},
			exp: tcExpected{
				val: uuid.Nil,
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "invoice_no_order_id",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{
								Metadata: map[string]string{"key": "value"},
							},
						},
					},
				},
			},
			exp: tcExpected{
				val: uuid.Nil,
				err: errStripeOrderIDMissing,
			},
		},

		{
			name: "invoice_valid",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{
								Metadata: map[string]string{
									"orderID": "f100ded0-0000-4000-a000-000000000000",
								},
							},
						},
					},
				},
			},
			exp: tcExpected{
				val: uuid.Must(uuid.FromString("f100ded0-0000-4000-a000-000000000000")),
			},
		},

		{
			name: "sub_no_order_id",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{
					ID:       "sub_id",
					Metadata: map[string]string{"key": "value"},
				},
			},
			exp: tcExpected{
				val: uuid.Nil,
				err: errStripeOrderIDMissing,
			},
		},

		{
			name: "sub_valid",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "customer.subscription.deleted"},
				sub: &stripe.Subscription{
					ID: "sub_id",
					Metadata: map[string]string{
						"orderID": "f100ded0-0000-4000-a000-000000000000",
					},
				},
			},
			exp: tcExpected{
				val: uuid.Must(uuid.FromString("f100ded0-0000-4000-a000-000000000000")),
			},
		},

		{
			name: "payment_intent_valid",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "payment_intent.succeeded"},
				paymentIntent: &stripe.PaymentIntent{
					Metadata: map[string]string{
						"orderID": "f100ded0-0000-4000-a000-000000000000",
					},
				},
			},
			exp: tcExpected{
				val: uuid.Must(uuid.FromString("f100ded0-0000-4000-a000-000000000000")),
			},
		},

		{
			name: "unsupported",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "unsupported"},
			},
			exp: tcExpected{
				val: uuid.Nil,
				err: errStripeUnsupportedEvent,
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.orderID()
			must.Equal(t, tc.exp.err, err)

			should.Equal(t, tc.exp.val, actual)
		})
	}
}

func TestStripeNotification_expiresTime(t *testing.T) {
	type tcExpected struct {
		val time.Time
		err error
	}

	type testCase struct {
		name  string
		given *stripeNotification
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "no_invoice",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
			},
			exp: tcExpected{
				err: errStripeUnsupportedEvent,
			},
		},

		{
			name: "invoice_no_lines",
			given: &stripeNotification{
				raw:     &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "invoice_no_empty_lintes",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{},
				},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "invoice_no_period",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{{}},
					},
				},
			},
			exp: tcExpected{
				err: errStripeInvalidSubPeriod,
			},
		},

		{
			name: "invoice_zero_period",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{
								Period: &stripe.Period{},
							},
						},
					},
				},
			},
			exp: tcExpected{
				err: errStripeInvalidSubPeriod,
			},
		},

		{
			name: "valid",
			given: &stripeNotification{
				raw: &stripe.Event{Type: "invoice.paid"},
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{
								Period: &stripe.Period{
									Start: 1719792000,
									End:   1722470400,
								},
							},
						},
					},
				},
			},
			exp: tcExpected{
				val: time.Date(2024, time.August, 1, 0, 0, 0, 0, time.UTC),
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.expiresTime()
			must.Equal(t, tc.exp.err, err)

			should.Equal(t, tc.exp.val, actual)
		})
	}
}

func TestStripeNotification_umaData(t *testing.T) {
	type tcExpected struct {
		val promoMonthlyAnnualData
		err error
	}

	type testCase struct {
		name  string
		given *stripeNotification
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "no_lines",
			given: &stripeNotification{
				invoice: &stripe.Invoice{},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "empty_lines",
			given: &stripeNotification{
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{},
				},
			},
			exp: tcExpected{
				err: errStripeNoInvoiceLines,
			},
		},

		{
			name: "incomplete_data",
			given: &stripeNotification{
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{Metadata: map[string]string{"uma__order_id": "order_id"}},
						},
					},
				},
			},
			exp: tcExpected{
				err: errStripeIncompleteUMAData,
			},
		},

		{
			name: "valid",
			given: &stripeNotification{
				invoice: &stripe.Invoice{
					Lines: &stripe.InvoiceLineItemList{
						Data: []*stripe.InvoiceLineItem{
							{
								Metadata: map[string]string{
									"uma__st_sub_id": "st_sub_id",
									"uma__sub_id":    "sub_id",
									"uma__order_id":  "order_id",
								},
							},
						},
					},
				},
			},
			exp: tcExpected{
				val: promoMonthlyAnnualData{
					stripeSubID: "st_sub_id",
					subID:       "sub_id",
					orderID:     "order_id",
				},
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.umaData()
			must.ErrorIs(t, err, tc.exp.err)

			should.Equal(t, tc.exp.val, actual)
		})
	}
}

func Test_extractUMA(t *testing.T) {
	type tcExpected struct {
		val promoMonthlyAnnualData
		err error
	}

	type testCase struct {
		name  string
		given map[string]string
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "nil_metadata",
			exp: tcExpected{
				err: errStripeIncompleteUMAData,
			},
		},

		{
			name:  "missing_order_id",
			given: map[string]string{"uma__st_sub_id": "st_sub_id", "uma__sub_id": "sub_id"},
			exp: tcExpected{
				err: errStripeIncompleteUMAData,
			},
		},

		{
			name:  "missing_sub_id",
			given: map[string]string{"uma__st_sub_id": "st_sub_id", "uma__order_id": "order_id"},
			exp: tcExpected{
				err: errStripeIncompleteUMAData,
			},
		},

		{
			name:  "missing_st_sub_id",
			given: map[string]string{"uma__sub_id": "sub_id", "uma__order_id": "order_id"},
			exp: tcExpected{
				err: errStripeIncompleteUMAData,
			},
		},

		{
			name: "valid_no_coupon",
			given: map[string]string{
				"uma__st_sub_id": "st_sub_id",
				"uma__sub_id":    "sub_id",
				"uma__order_id":  "order_id",
			},
			exp: tcExpected{
				val: promoMonthlyAnnualData{
					stripeSubID: "st_sub_id",
					subID:       "sub_id",
					orderID:     "order_id",
				},
			},
		},

		{
			name: "valid_with_coupon",
			given: map[string]string{
				"uma__st_sub_id": "st_sub_id",
				"uma__sub_id":    "sub_id",
				"uma__order_id":  "order_id",
				"uma__coupon_id": "coup_id",
			},
			exp: tcExpected{
				val: promoMonthlyAnnualData{
					stripeSubID: "st_sub_id",
					subID:       "sub_id",
					orderID:     "order_id",
					coupID:      "coup_id",
				},
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := extractUMA(tc.given)
			must.ErrorIs(t, err, tc.exp.err)

			should.Equal(t, tc.exp.val, actual)
		})
	}
}

func TestStripeNotification_paymentID(t *testing.T) {
	type tcGiven struct {
		ntf *stripeNotification
	}

	type tcExpected struct {
		pid string
		err error
	}

	type testCase struct {
		name  string
		given tcGiven
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "error_unsupported_webhook_event",
			given: tcGiven{
				ntf: &stripeNotification{},
			},
			exp: tcExpected{
				err: errStripeUnsupportedEvent,
			},
		},

		{
			name: "success",
			given: tcGiven{
				ntf: &stripeNotification{
					paymentIntent: &stripe.PaymentIntent{
						ID: "id",
					},
				},
			},
			exp: tcExpected{
				pid: "id",
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.ntf.paymentID()
			must.ErrorIs(t, err, tc.exp.err)
			should.Equal(t, tc.exp.pid, actual)
		})
	}
}

func TestStripeNotification_paidAt(t *testing.T) {
	type tcGiven struct {
		ntf *stripeNotification
	}

	type tcExpected struct {
		paidt time.Time
		err   error
	}

	type testCase struct {
		name  string
		given tcGiven
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "error_unsupported_webhook_event",
			given: tcGiven{
				ntf: &stripeNotification{},
			},
			exp: tcExpected{
				err: errStripeUnsupportedEvent,
			},
		},

		{
			name: "success",
			given: tcGiven{
				ntf: &stripeNotification{
					paymentIntent: &stripe.PaymentIntent{
						Created: time.Date(2021, time.January, 20, 0, 0, 0, 0, time.UTC).Unix(),
						ID:      "id",
					},
				},
			},
			exp: tcExpected{
				paidt: time.Date(2021, time.January, 20, 0, 0, 0, 0, time.UTC),
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.given.ntf.paidAt()
			must.ErrorIs(t, err, tc.exp.err)
			should.Equal(t, tc.exp.paidt, actual)
		})
	}
}
