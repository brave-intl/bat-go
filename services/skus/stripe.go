package skus

import (
	"encoding/json"
	"strings"
	"time"

	uuid "github.com/satori/go.uuid"
	"github.com/stripe/stripe-go/v87"

	"github.com/brave-intl/bat-go/services/skus/model"
	v72 "github.com/brave-intl/bat-go/services/skus/xstripe/v72"
)

const (
	errStripeSkipEvent         = model.Error("stripe: skip webhook event")
	errStripeUnsupportedEvent  = model.Error("stripe: unsupported webhook event")
	errStripeNoInvoiceSub      = model.Error("stripe: no invoice subscription")
	errStripeNoInvoiceLines    = model.Error("stripe: no invoice lines")
	errStripeOrderIDMissing    = model.Error("stripe: order_id missing")
	errStripeInvalidSubPeriod  = model.Error("stripe: invalid subscription period")
	errStripeIncompleteUMAData = model.Error("stripe: incomplete upgrade monthly to annual data")
)

const meteredProductIDKey = "metered_product_id"

type stripeNotification struct {
	raw           *stripe.Event
	invoice       *stripe.Invoice
	sub           *stripe.Subscription
	paymentIntent *stripe.PaymentIntent
}

func parseStripeNotification(raw *stripe.Event) (*stripeNotification, error) {
	result := &stripeNotification{
		raw: raw,
	}

	switch raw.Type {
	case "invoice.paid", "invoice.payment_failed":
		var val *stripe.Invoice
		var err error

		if isLegacyAPIVersion(raw.APIVersion) {
			val, err = v72.Invoice(raw.Data.Raw)
		} else {
			val, err = parseStripeEventData[stripe.Invoice](raw.Data.Raw)
		}

		if err != nil {
			return nil, err
		}

		result.invoice = val

		return result, nil

	case "customer.subscription.deleted", "customer.subscription.updated":
		val, err := parseStripeEventData[stripe.Subscription](raw.Data.Raw)
		if err != nil {
			return nil, err
		}

		result.sub = val

		return result, nil

	case "payment_intent.succeeded":
		val, err := parseStripeEventData[stripe.PaymentIntent](raw.Data.Raw)
		if err != nil {
			return nil, err
		}

		result.paymentIntent = val

		return result, nil

	default:
		return nil, errStripeSkipEvent
	}
}

// isMeteredProduct reports whether the notification carries metered product metadata,
// which marks it as belonging to the subscriptions service rather than to skus.
func (x *stripeNotification) isMeteredProduct() bool {
	switch {
	case x.invoice != nil:
		if x.invoice.Lines == nil || len(x.invoice.Lines.Data) == 0 {
			return false
		}

		_, ok := x.invoice.Lines.Data[0].Metadata[meteredProductIDKey]

		return ok

	case x.sub != nil:
		_, ok := x.sub.Metadata[meteredProductIDKey]

		return ok

	case x.paymentIntent != nil:
		_, ok := x.paymentIntent.Metadata[meteredProductIDKey]

		return ok

	default:
		return false
	}
}

func (x *stripeNotification) shouldProcess() bool {
	if x.isMeteredProduct() {
		return false
	}

	return x.shouldRenew() || x.shouldCancel() || x.shouldRecordPayFailure() || x.shouldActivatePL() || x.shouldExpireIncompletePayment()
}

func (x *stripeNotification) shouldRenew() bool {
	return x.invoice != nil && x.raw.Type == "invoice.paid" && !x.isGuestCheckoutSession()
}

func (x *stripeNotification) shouldCancel() bool {
	return x.sub != nil && x.raw.Type == "customer.subscription.deleted"
}

func (x *stripeNotification) shouldActivatePL() bool {
	return x.paymentIntent != nil && x.raw.Type == "payment_intent.succeeded"
}

func (x *stripeNotification) shouldRecordPayFailure() bool {
	return x.invoice != nil && x.raw.Type == "invoice.payment_failed"
}

func (x *stripeNotification) shouldExpireIncompletePayment() bool {
	return x.sub != nil && x.raw.Type == "customer.subscription.updated" && x.sub.Status == stripe.SubscriptionStatusIncompleteExpired
}

func (x *stripeNotification) isGuestCheckoutSession() bool {
	return x.invoice != nil && x.invoice.Metadata["checkout_type"] == "guest" && x.raw.Type == "invoice.paid" && x.invoice.BillingReason == stripe.InvoiceBillingReasonSubscriptionCreate
}

func (x *stripeNotification) ntfType() string {
	return string(x.raw.Type)
}

func (x *stripeNotification) ntfSubType() string {
	switch {
	case x.invoice != nil && x.sub == nil && x.paymentIntent == nil:
		return "invoice"

	case x.sub != nil && x.invoice == nil && x.paymentIntent == nil:
		return "subscription"

	case x.paymentIntent != nil && x.sub == nil && x.invoice == nil:
		return "payment_intent"

	default:
		return "unknown"
	}
}

func (x *stripeNotification) effect() string {
	switch {
	case x.isMeteredProduct():
		return "skip_metered_product"

	case x.shouldRenew():
		return "renew"

	case x.shouldCancel():
		return "cancel"

	case x.shouldRecordPayFailure():
		return "record_payment_failure"

	case x.shouldActivatePL():
		return "activate_perpetual_license"

	case x.shouldExpireIncompletePayment():
		return "expire_incomplete_payment"

	default:
		return "skip"
	}
}

func (x *stripeNotification) subID() (string, error) {
	switch {
	case x.invoice != nil:
		if x.invoice.Parent == nil || x.invoice.Parent.SubscriptionDetails == nil || x.invoice.Parent.SubscriptionDetails.Subscription == nil {
			return "", errStripeNoInvoiceSub
		}

		return x.invoice.Parent.SubscriptionDetails.Subscription.ID, nil

	case x.sub != nil:
		return x.sub.ID, nil

	default:
		return "", errStripeUnsupportedEvent
	}
}

// isLegacyAPIVersion reports whether eventAPIVersion belongs to a different
// release train than the one stripe-go v87 is pinned to (stripe.APIVersion).
// Stripe webhook endpoints are pinned to a specific API version at creation
// time, so events delivered by an endpoint predating the release-train
// versioning scheme (e.g. "2022-11-15") need to be parsed using the matching
// legacy struct shape instead of the current one.
func isLegacyAPIVersion(eventAPIVersion string) bool {
	cur := strings.SplitN(stripe.APIVersion, ".", 2)
	evt := strings.SplitN(eventAPIVersion, ".", 2)

	return !(len(cur) == 2 && len(evt) == 2 && cur[1] == evt[1])
}

func (x *stripeNotification) orderID() (uuid.UUID, error) {
	switch {
	case x.invoice != nil:
		if x.invoice.Lines == nil || len(x.invoice.Lines.Data) == 0 {
			return uuid.Nil, errStripeNoInvoiceLines
		}

		id, ok := x.invoice.Lines.Data[0].Metadata["orderID"]
		if !ok {
			return uuid.Nil, errStripeOrderIDMissing
		}

		return uuid.FromString(id)

	case x.sub != nil:
		id, ok := x.sub.Metadata["orderID"]
		if !ok {
			return uuid.Nil, errStripeOrderIDMissing
		}

		return uuid.FromString(id)

	case x.paymentIntent != nil:
		id, ok := x.paymentIntent.Metadata["orderID"]
		if !ok {
			return uuid.Nil, errStripeOrderIDMissing
		}

		return uuid.FromString(id)

	default:
		return uuid.Nil, errStripeUnsupportedEvent
	}
}

func (x *stripeNotification) paymentID() (string, error) {
	if x.paymentIntent == nil {
		return "", errStripeUnsupportedEvent
	}

	return x.paymentIntent.ID, nil
}

func (x *stripeNotification) paidAt() (time.Time, error) {
	if x.paymentIntent == nil {
		return time.Time{}, errStripeUnsupportedEvent
	}

	return time.Unix(x.paymentIntent.Created, 0).UTC(), nil
}

func (x *stripeNotification) expiresTime() (time.Time, error) {
	if x.invoice == nil {
		return time.Time{}, errStripeUnsupportedEvent
	}

	if x.invoice.Lines == nil || len(x.invoice.Lines.Data) == 0 {
		return time.Time{}, errStripeNoInvoiceLines
	}

	sub := x.invoice.Lines.Data[0]
	if sub.Period == nil || sub.Period.End == 0 {
		return time.Time{}, errStripeInvalidSubPeriod
	}

	return time.Unix(sub.Period.End, 0).UTC(), nil
}

type promoMonthlyAnnualData struct {
	subID       string
	orderID     string
	coupID      string
	stripeSubID string
}

func (x *stripeNotification) umaData() (promoMonthlyAnnualData, error) {
	if x.invoice.Lines == nil || len(x.invoice.Lines.Data) == 0 {
		return promoMonthlyAnnualData{}, errStripeNoInvoiceLines
	}

	return extractUMA(x.invoice.Lines.Data[0].Metadata)
}

func extractUMA(metadata map[string]string) (promoMonthlyAnnualData, error) {
	stSubID, ok1 := metadata["uma__st_sub_id"]
	subID, ok2 := metadata["uma__sub_id"]
	ordID, ok3 := metadata["uma__order_id"]

	// For MtoA, there should be all three pieces.
	// Other combinations are invalid.
	if ok1 && ok2 && ok3 {
		result := promoMonthlyAnnualData{
			stripeSubID: stSubID,
			subID:       subID,
			orderID:     ordID,
		}

		// Coupon is optional.
		if coupID, ok := metadata["uma__coupon_id"]; ok {
			result.coupID = coupID
		}

		return result, nil
	}

	return promoMonthlyAnnualData{}, errStripeIncompleteUMAData
}

func parseStripeEventData[T any](data []byte) (*T, error) {
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}

	return &result, nil
}
