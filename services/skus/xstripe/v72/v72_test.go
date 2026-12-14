package v72

import (
	"testing"

	should "github.com/stretchr/testify/assert"
	must "github.com/stretchr/testify/require"
)

func TestInvoice(t *testing.T) {
	type tcGiven struct {
		raw string
	}

	type tcExpected struct {
		id          string
		subID       string
		hasParent   bool
		errExpected bool
	}

	type testCase struct {
		name  string
		given tcGiven
		exp   tcExpected
	}

	tests := []testCase{
		{
			name: "relocates_bare_id_subscription",
			given: tcGiven{
				raw: `{"id":"in_123","subscription":"sub_abc","lines":{"data":[{"metadata":{"orderID":"ord_1"}}]}}`,
			},
			exp: tcExpected{
				id:        "in_123",
				subID:     "sub_abc",
				hasParent: true,
			},
		},

		{
			name: "relocates_expanded_subscription",
			given: tcGiven{
				raw: `{"id":"in_123","subscription":{"id":"sub_abc","object":"subscription"}}`,
			},
			exp: tcExpected{
				id:        "in_123",
				subID:     "sub_abc",
				hasParent: true,
			},
		},

		{
			name: "no_subscription_field",
			given: tcGiven{
				raw: `{"id":"in_123"}`,
			},
			exp: tcExpected{
				id:        "in_123",
				hasParent: false,
			},
		},

		{
			name: "invalid_json",
			given: tcGiven{
				raw: `not json`,
			},
			exp: tcExpected{
				errExpected: true,
			},
		},
	}

	for i := range tests {
		tc := tests[i]

		t.Run(tc.name, func(t *testing.T) {
			inv, err := Invoice([]byte(tc.given.raw))
			if tc.exp.errExpected {
				must.Error(t, err)
				return
			}
			must.NoError(t, err)

			should.Equal(t, tc.exp.id, inv.ID)

			if !tc.exp.hasParent {
				should.Nil(t, inv.Parent)
				return
			}

			must.NotNil(t, inv.Parent)
			must.NotNil(t, inv.Parent.SubscriptionDetails)
			must.NotNil(t, inv.Parent.SubscriptionDetails.Subscription)
			should.Equal(t, tc.exp.subID, inv.Parent.SubscriptionDetails.Subscription.ID)
		})
	}
}
