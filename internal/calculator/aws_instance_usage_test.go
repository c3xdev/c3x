package calculator_test

import (
	"context"
	"testing"

	"github.com/c3xdev/c3x/internal/domain"
	"github.com/c3xdev/c3x/internal/pricing"
	"github.com/c3xdev/c3x/internal/usage"
	"github.com/shopspring/decimal"
)

// These tests run usage-file values through usage.Apply AND the engine.
// The usage tests alone only prove a key lands on the resource; the
// catalog fixture alone prices with no usage at all. Neither caught
// aws_instance ignoring monthly_hrs and reserved_instance_* keys.

var m5xlargeFilters = []pricing.KV{
	{Key: "instanceType", Value: "m5.xlarge"},
	{Key: "operatingSystem", Value: "Linux"},
	{Key: "preInstalledSw", Value: "NA"},
	{Key: "tenancy", Value: "Shared"},
	{Key: "capacitystatus", Value: "Used"},
}

func ec2Stub() *pricing.Stub {
	stub := pricing.NewStub()
	base := pricing.Query{
		Provider: "aws", Service: "AmazonEC2", ProductFamily: "Compute Instance",
		Region: "us-east-1", AttributeFilters: m5xlargeFilters,
	}
	od := base
	od.PurchaseOption = "on_demand"
	stub.Set(od, decimal.RequireFromString("0.192"))

	ri := func(term, class, payment, rate string) {
		q := base
		q.PurchaseOption = "reserved"
		q.PriceFilters = []pricing.KV{
			{Key: "termLength", Value: term},
			{Key: "termOfferingClass", Value: class},
			{Key: "termPurchaseOption", Value: payment},
		}
		stub.Set(q, decimal.RequireFromString(rate))
	}
	ri("3yr", "standard", "No Upfront", "0.083")
	ri("1yr", "convertible", "Partial Upfront", "0.067")
	return stub
}

func estimateWithUsage(t *testing.T, u map[string]any) domain.Cost {
	t.Helper()
	region := "us-east-1"
	rs := []domain.Resource{{
		Ref:        domain.Reference{Kind: "aws_instance", Name: "web"},
		Region:     &region,
		Attributes: map[string]any{"instance_type": "m5.xlarge"},
	}}
	if unmatched := usage.Apply(rs, usage.File{
		Version:       usage.CurrentSchemaVersion,
		ResourceUsage: map[string]map[string]any{"aws_instance.web": u},
	}); len(unmatched) != 0 {
		t.Fatalf("usage unmatched: %v", unmatched)
	}
	est, err := newEngine(t, ec2Stub()).Estimate(context.Background(), rs)
	if err != nil {
		t.Fatalf("Estimate: %v", err)
	}
	return est.Costs[0]
}

func TestAwsInstanceUsageDrivesCompute(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		usage map[string]any
		dim   string
		qty   float64
		total string
	}{
		{"no usage: on-demand 730h", map[string]any{}, "compute_hours", 730, "140.16"},
		{"monthly_hrs", map[string]any{"monthly_hrs": 100}, "compute_hours", 100, "19.2"},
		{"3_year reserved, defaults", map[string]any{"reserved_instance_term": "3_year"},
			"compute_reserved", 730, "60.59"},
		{"reserved bills every hour despite monthly_hrs", map[string]any{
			"reserved_instance_term": "3_year", "monthly_hrs": 100,
		}, "compute_reserved", 730, "60.59"},
		{"1_year convertible partial upfront", map[string]any{
			"reserved_instance_term":           "1_year",
			"reserved_instance_type":           "convertible",
			"reserved_instance_payment_option": "partial_upfront",
		}, "compute_reserved", 730, "48.91"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := estimateWithUsage(t, tc.usage)
			q := lineQty(c)
			if q[tc.dim] != tc.qty {
				t.Errorf("%s qty = %v, want %v (lines %v)", tc.dim, q[tc.dim], tc.qty, q)
			}
			other := map[string]string{"compute_hours": "compute_reserved", "compute_reserved": "compute_hours"}[tc.dim]
			if _, ok := q[other]; ok {
				t.Errorf("unexpected %s line alongside %s: %v", other, tc.dim, q)
			}
			if want := decimal.RequireFromString(tc.total); !c.MonthlySubtotal.Equal(want) {
				t.Errorf("subtotal = %s, want %s", c.MonthlySubtotal, want)
			}
		})
	}
}
