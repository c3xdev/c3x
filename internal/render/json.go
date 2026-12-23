package render

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/c3xdev/c3x/internal/domain"
	"github.com/shopspring/decimal"
)

// RenderJSON marshals an Estimate to indented JSON. The serialised
// shape is the public contract for `c3x estimate --format json`; any
// future schema change to domain.Estimate's exported fields is a
// breaking change.
func RenderJSON(est domain.Estimate) (string, error) {
	view := estimateView{
		Project:      est.Project,
		Costs:        toCostViews(est.Costs),
		ProjectTotal: est.ProjectTotal.String(),
		Currency:     est.Currency.String(),
		GeneratedAt:  est.GeneratedAt.UTC().Format("2006-01-02T15:04:05Z"),
		CaveatCount:  est.CaveatCount(),
		Baseline:     toBaselineView(est.Baseline),
	}
	b, err := json.MarshalIndent(view, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal estimate: %w", err)
	}
	return string(b) + "\n", nil
}

// RenderJSONDiff marshals a Diff to indented JSON. Same versioning
// contract as RenderJSON.
func RenderJSONDiff(d domain.Diff) (string, error) {
	view := diffView{
		BaselineTotal: d.BaselineTotal.String(),
		CurrentTotal:  d.CurrentTotal.String(),
		TotalDelta:    d.TotalDelta.String(),
		Currency:      d.Currency.String(),
		Resources:     make([]deltaView, 0, len(d.Resources)),
	}
	for _, r := range d.Resources {
		view.Resources = append(view.Resources, deltaView{
			Kind:     r.Kind.String(),
			Resource: r.Resource.Label(),
			Baseline: r.Baseline.String(),
			Current:  r.Current.String(),
			Delta:    r.Delta.String(),
		})
	}
	b, err := json.MarshalIndent(view, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal diff: %w", err)
	}
	return string(b) + "\n", nil
}

// DecodeEstimate parses a JSON byte slice produced by [RenderJSON]
// back into a domain.Estimate. The on-disk contract is the view
// schema; we round-trip explicitly here so a baseline file saved by
// one c3x version still loads on the next.
//
// `c3x diff --baseline=path.json` lives on top of this — without a
// round-trippable JSON contract there's no diff command worth
// shipping.
func DecodeEstimate(raw []byte) (domain.Estimate, error) {
	var v estimateView
	if err := json.Unmarshal(raw, &v); err != nil {
		return domain.Estimate{}, fmt.Errorf("unmarshal estimate: %w", err)
	}
	cur, err := domain.ParseCurrency(v.Currency)
	if err != nil {
		return domain.Estimate{}, fmt.Errorf("baseline currency: %w", err)
	}
	costs, err := costsFromViews(v.Costs, cur)
	if err != nil {
		return domain.Estimate{}, err
	}
	total, err := decimal.NewFromString(v.ProjectTotal)
	if err != nil {
		return domain.Estimate{}, fmt.Errorf("project_total %q: %w", v.ProjectTotal, err)
	}
	ts, _ := time.Parse("2006-01-02T15:04:05Z", v.GeneratedAt)
	baseline, err := baselineFromView(v.Baseline, cur)
	if err != nil {
		return domain.Estimate{}, err
	}
	return domain.Estimate{
		Baseline:     baseline,
		Project:      v.Project,
		Costs:        costs,
		ProjectTotal: total,
		Currency:     cur,
		GeneratedAt:  ts,
	}, nil
}

func costsFromViews(views []costView, cur domain.Currency) ([]domain.Cost, error) {
	out := make([]domain.Cost, 0, len(views))
	for _, v := range views {
		items := make([]domain.LineItem, 0, len(v.LineItems))
		for _, li := range v.LineItems {
			q, err := decimal.NewFromString(li.Quantity)
			if err != nil {
				return nil, fmt.Errorf("line item %q quantity: %w", li.Dimension, err)
			}
			r, err := decimal.NewFromString(li.UnitRate)
			if err != nil {
				return nil, fmt.Errorf("line item %q rate: %w", li.Dimension, err)
			}
			m, err := decimal.NewFromString(li.MonthlyCost)
			if err != nil {
				return nil, fmt.Errorf("line item %q cost: %w", li.Dimension, err)
			}
			items = append(items, domain.LineItem{
				Dimension:   li.Dimension,
				Description: li.Description,
				Unit:        li.Unit,
				Quantity:    q,
				UnitRate:    r,
				MonthlyCost: m,
				PriceSource: li.PriceSource,
				Caveats:     fromCaveatViews(li.Caveats),
			})
		}
		subtotal, err := decimal.NewFromString(v.MonthlySubtotal)
		if err != nil {
			return nil, fmt.Errorf("subtotal of %q: %w", v.Resource, err)
		}
		out = append(out, domain.Cost{
			Resource:        domain.Reference{Kind: v.Kind, Name: v.Name},
			LineItems:       items,
			MonthlySubtotal: subtotal,
			Currency:        cur,
			ResourceCaveats: fromCaveatViews(v.Caveats),
			Action:          domain.PlanAction(v.Action),
		})
	}
	return out, nil
}

// View types render Decimals as strings so JSON consumers don't lose
// precision through a float round-trip. They mirror domain.* but are
// explicit because the on-disk contract should be stable independent
// of internal type churn.

type estimateView struct {
	// Project identifies what was estimated (see domain.Estimate.Project).
	// Omitted when empty so files saved by older versions stay
	// byte-identical on a round trip.
	Project      string     `json:"project,omitempty"`
	Costs        []costView `json:"costs"`
	ProjectTotal string     `json:"project_total"`
	Currency     string     `json:"currency"`
	GeneratedAt  string     `json:"generated_at"`
	// CaveatCount is the number of caveats across the estimate: zero
	// means every line is a matched price for the resource as
	// configured. Always present so pipelines can gate on it.
	CaveatCount int `json:"caveat_count"`
	// Baseline is the cost before the change, present when the estimate
	// ran on a plan JSON (see domain.Estimate.Baseline).
	Baseline *baselineView `json:"baseline,omitempty"`
}

// baselineView is the before side of a plan: each resource's subtotal
// and their total, which is all a cost diff needs. Line items are left
// out to keep the file small.
type baselineView struct {
	ProjectTotal string             `json:"project_total"`
	Costs        []baselineCostView `json:"costs"`
}

type baselineCostView struct {
	Resource        string `json:"resource"`
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	MonthlySubtotal string `json:"monthly_subtotal"`
}

func toBaselineView(b *domain.Estimate) *baselineView {
	if b == nil {
		return nil
	}
	v := &baselineView{
		ProjectTotal: b.ProjectTotal.String(),
		Costs:        make([]baselineCostView, 0, len(b.Costs)),
	}
	for _, c := range b.Costs {
		v.Costs = append(v.Costs, baselineCostView{
			Resource:        c.Resource.Label(),
			Kind:            c.Resource.Kind,
			Name:            c.Resource.Name,
			MonthlySubtotal: c.MonthlySubtotal.String(),
		})
	}
	return v
}

func baselineFromView(v *baselineView, cur domain.Currency) (*domain.Estimate, error) {
	if v == nil {
		return nil, nil
	}
	total, err := decimal.NewFromString(v.ProjectTotal)
	if err != nil {
		return nil, fmt.Errorf("baseline project_total %q: %w", v.ProjectTotal, err)
	}
	costs := make([]domain.Cost, 0, len(v.Costs))
	for _, c := range v.Costs {
		sub, err := decimal.NewFromString(c.MonthlySubtotal)
		if err != nil {
			return nil, fmt.Errorf("baseline subtotal of %q: %w", c.Resource, err)
		}
		costs = append(costs, domain.Cost{
			Resource:        domain.Reference{Kind: c.Kind, Name: c.Name},
			MonthlySubtotal: sub,
			Currency:        cur,
		})
	}
	return &domain.Estimate{Costs: costs, ProjectTotal: total, Currency: cur}, nil
}

type caveatView struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func toCaveatViews(cs []domain.Caveat) []caveatView {
	if len(cs) == 0 {
		return nil
	}
	out := make([]caveatView, len(cs))
	for i, c := range cs {
		out[i] = caveatView{Code: c.Code, Detail: c.Detail}
	}
	return out
}

// fromCaveatViews is the inverse of toCaveatViews, so a saved estimate
// keeps its caveats when it is read back (for a combined PR comment, or
// --strict on one).
func fromCaveatViews(vs []caveatView) []domain.Caveat {
	if len(vs) == 0 {
		return nil
	}
	out := make([]domain.Caveat, len(vs))
	for i, v := range vs {
		out[i] = domain.Caveat{Code: v.Code, Detail: v.Detail}
	}
	return out
}

type costView struct {
	Resource        string         `json:"resource"`
	Kind            string         `json:"kind"`
	Name            string         `json:"name"`
	LineItems       []lineItemView `json:"line_items"`
	MonthlySubtotal string         `json:"monthly_subtotal"`
	Currency        string         `json:"currency"`
	Caveats         []caveatView   `json:"caveats,omitempty"`
	// Action is the plan action (create, update, delete, no-op) when the
	// estimate ran on a plan JSON. A "delete" cost is listed but not in
	// project_total: the resource will not exist after apply.
	Action string `json:"action,omitempty"`
}

type lineItemView struct {
	Dimension   string       `json:"dimension"`
	Description string       `json:"description"`
	Unit        string       `json:"unit"`
	Quantity    string       `json:"quantity"`
	UnitRate    string       `json:"unit_rate"`
	MonthlyCost string       `json:"monthly_cost"`
	PriceSource string       `json:"price_source"`
	Caveats     []caveatView `json:"caveats,omitempty"`
}

type diffView struct {
	BaselineTotal string      `json:"baseline_total"`
	CurrentTotal  string      `json:"current_total"`
	TotalDelta    string      `json:"total_delta"`
	Currency      string      `json:"currency"`
	Resources     []deltaView `json:"resources"`
}

type deltaView struct {
	Kind     string `json:"kind"`
	Resource string `json:"resource"`
	Baseline string `json:"baseline"`
	Current  string `json:"current"`
	Delta    string `json:"delta"`
}

func toCostViews(costs []domain.Cost) []costView {
	out := make([]costView, 0, len(costs))
	for _, c := range costs {
		items := make([]lineItemView, 0, len(c.LineItems))
		for _, li := range c.LineItems {
			items = append(items, lineItemView{
				Dimension:   li.Dimension,
				Description: li.Description,
				Unit:        li.Unit,
				Quantity:    li.Quantity.String(),
				UnitRate:    li.UnitRate.String(),
				MonthlyCost: li.MonthlyCost.String(),
				PriceSource: li.PriceSource,
				Caveats:     toCaveatViews(li.Caveats),
			})
		}
		out = append(out, costView{
			Resource:        c.Resource.Label(),
			Kind:            c.Resource.Kind,
			Name:            c.Resource.Name,
			LineItems:       items,
			MonthlySubtotal: c.MonthlySubtotal.String(),
			Currency:        c.Currency.String(),
			Caveats:         toCaveatViews(c.ResourceCaveats),
			Action:          string(c.Action),
		})
	}
	return out
}
