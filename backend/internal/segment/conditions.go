package segment

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Everyone targets the whole user base. It exists so that a mass send is always
// a stated choice and never the side effect of an empty rule.
type Everyone struct {
	Type string `json:"type"`
}

func (*Everyone) normalize() error { return nil }
func (*Everyone) sql(*args) string { return "TRUE" }
func (*Everyone) describe() string { return "all users" }

type City struct {
	Type   string   `json:"type"`
	Op     string   `json:"op"` // in | not_in
	Values []string `json:"values"`
}

func (c *City) normalize() error {
	if c.Op != "in" && c.Op != "not_in" {
		return fmt.Errorf("invalid city operator %q", c.Op)
	}
	if len(c.Values) == 0 || len(c.Values) > len(Cities) {
		return errors.New("the city list is empty or too long")
	}
	var out []string
	for _, v := range c.Values {
		name, ok := CanonicalCity(v)
		if !ok {
			return fmt.Errorf("unknown city %q", v)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	c.Values = out
	return nil
}

func (c *City) sql(a *args) string {
	if c.Op == "not_in" {
		return "u.city <> ALL(" + a.bind(c.Values) + "::text[])"
	}
	return "u.city = ANY(" + a.bind(c.Values) + "::text[])"
}

func (c *City) describe() string {
	list := strings.Join(c.Values, ", ")
	if c.Op == "not_in" {
		return "does not live in " + list
	}
	return "lives in " + list
}

type Gender struct {
	Type  string `json:"type"`
	Value string `json:"value"` // female | male
}

func (g *Gender) normalize() error {
	if g.Value != "female" && g.Value != "male" {
		return fmt.Errorf("invalid gender %q", g.Value)
	}
	return nil
}
func (g *Gender) sql(a *args) string { return "u.gender = " + a.bind(g.Value) }
func (g *Gender) describe() string {
	if g.Value == "female" {
		return "female"
	}
	return "male"
}

type Age struct {
	Type string `json:"type"`
	Min  *int   `json:"min"`
	Max  *int   `json:"max"`
}

func (c *Age) normalize() error { return checkRange("age", c.Min, c.Max, 0, 120) }

func (c *Age) sql(a *args) string {
	var p []string
	if c.Min != nil {
		p = append(p, "u.birth_date <= CURRENT_DATE - make_interval(years => "+a.bind(*c.Min)+"::int)")
	}
	if c.Max != nil { // still c.Max years old means the next birthday has not come yet
		p = append(p, "u.birth_date > CURRENT_DATE - make_interval(years => "+a.bind(*c.Max+1)+"::int)")
	}
	return strings.Join(p, " AND ")
}

func (c *Age) describe() string { return "aged " + describeRange(c.Min, c.Max, "") }

// Event is about behaviour: did (or did not) do something in a time window.
type Event struct {
	Type       string  `json:"type"`
	Event      string  `json:"event"`
	Performed  bool    `json:"performed"`
	WithinDays *int    `json:"within_days"` // null = any time
	Category   *string `json:"category"`    // null = any category
	MinCount   int     `json:"min_count"`
}

var eventNames = map[string][2]string{ // past tense, base form
	"visit":       {"visited the site", "visit the site"},
	"add_to_cart": {"added to cart", "add to cart"},
	"purchase":    {"made a purchase", "make a purchase"},
}

// Categories maps a product category to its label.
var Categories = map[string]string{
	"electronics": "electronics", "fashion": "fashion", "beauty": "beauty",
	"home": "home and living", "sports": "sports", "books": "books",
}

func (e *Event) normalize() error {
	if _, ok := eventNames[e.Event]; !ok {
		return fmt.Errorf("unknown event %q", e.Event)
	}
	if e.Category != nil {
		if _, ok := Categories[*e.Category]; !ok {
			return fmt.Errorf("unknown category %q", *e.Category)
		}
	}
	if err := checkDays(e.WithinDays); err != nil {
		return err
	}
	if e.MinCount < 1 || e.MinCount > 1000 {
		return errors.New("min_count must be between 1 and 1000")
	}
	if !e.Performed && e.MinCount != 1 {
		return errors.New("min_count must be 1 when performed is false")
	}
	return nil
}

func (e *Event) sql(a *args) string {
	q := "FROM events e WHERE e.user_id = u.id AND e.type = " + a.bind(e.Event)
	if e.WithinDays != nil {
		q += " AND e.occurred_at >= now() - make_interval(days => " + a.bind(*e.WithinDays) + "::int)"
	}
	if e.Category != nil {
		q += " AND e.category = " + a.bind(*e.Category)
	}
	switch {
	case !e.Performed:
		return "NOT EXISTS (SELECT 1 " + q + ")"
	case e.MinCount > 1:
		return "(SELECT count(*) " + q + ") >= " + a.bind(e.MinCount)
	default:
		return "EXISTS (SELECT 1 " + q + ")"
	}
}

func (e *Event) describe() string {
	names := eventNames[e.Event]
	text := names[0]
	switch {
	case !e.Performed && e.WithinDays == nil:
		text = "never " + names[0]
	case !e.Performed:
		text = "did not " + names[1]
	case e.MinCount > 1:
		text += fmt.Sprintf(" at least %d times", e.MinCount)
	}
	if e.Category != nil {
		text += " in " + Categories[*e.Category]
	}
	return text + describeWindow(e.WithinDays)
}

type TotalSpend struct {
	Type       string `json:"type"`
	Min        *int   `json:"min"` // TL
	Max        *int   `json:"max"`
	WithinDays *int   `json:"within_days"`
}

func (c *TotalSpend) normalize() error {
	if err := checkDays(c.WithinDays); err != nil {
		return err
	}
	return checkRange("spend", c.Min, c.Max, 0, 100_000_000)
}

func (c *TotalSpend) sql(a *args) string {
	sum := "(SELECT COALESCE(sum(e.amount), 0) FROM events e WHERE e.user_id = u.id AND e.type = 'purchase'"
	if c.WithinDays != nil {
		sum += " AND e.occurred_at >= now() - make_interval(days => " + a.bind(*c.WithinDays) + "::int)"
	}
	sum += ")"
	var p []string
	if c.Min != nil {
		p = append(p, sum+" >= "+a.bind(*c.Min)+"::int")
	}
	if c.Max != nil {
		p = append(p, sum+" <= "+a.bind(*c.Max)+"::int")
	}
	return strings.Join(p, " AND ")
}

func (c *TotalSpend) describe() string {
	return "spent " + describeRange(c.Min, c.Max, " TL") + describeWindow(c.WithinDays)
}

type Signup struct {
	Type       string `json:"type"`
	MinDaysAgo *int   `json:"min_days_ago"` // signed up at least this long ago
	MaxDaysAgo *int   `json:"max_days_ago"` // signed up within this many days
}

func (c *Signup) normalize() error {
	return checkRange("signup", c.MinDaysAgo, c.MaxDaysAgo, 0, maxDays)
}

func (c *Signup) sql(a *args) string {
	var p []string
	if c.MinDaysAgo != nil {
		p = append(p, "u.created_at <= now() - make_interval(days => "+a.bind(*c.MinDaysAgo)+"::int)")
	}
	if c.MaxDaysAgo != nil {
		p = append(p, "u.created_at >= now() - make_interval(days => "+a.bind(*c.MaxDaysAgo)+"::int)")
	}
	return strings.Join(p, " AND ")
}

func (c *Signup) describe() string {
	switch {
	case c.MinDaysAgo == nil:
		return fmt.Sprintf("signed up in the last %d days", *c.MaxDaysAgo)
	case c.MaxDaysAgo == nil:
		return fmt.Sprintf("signed up at least %d days ago", *c.MinDaysAgo)
	default:
		return fmt.Sprintf("signed up %d to %d days ago", *c.MinDaysAgo, *c.MaxDaysAgo)
	}
}

func checkDays(d *int) error {
	if d != nil && (*d < 1 || *d > maxDays) {
		return fmt.Errorf("the number of days must be between 1 and %d", maxDays)
	}
	return nil
}

func checkRange(name string, lo, hi *int, floor, ceil int) error {
	if lo == nil && hi == nil {
		return fmt.Errorf("%s needs a lower or an upper bound", name)
	}
	for _, v := range []*int{lo, hi} {
		if v != nil && (*v < floor || *v > ceil) {
			return fmt.Errorf("%s must be between %d and %d", name, floor, ceil)
		}
	}
	if lo != nil && hi != nil && *lo > *hi {
		return fmt.Errorf("the lower bound of %s is above the upper bound", name)
	}
	return nil
}

func describeRange(lo, hi *int, unit string) string {
	switch {
	case hi == nil:
		return fmt.Sprintf("at least %d%s", *lo, unit)
	case lo == nil:
		return fmt.Sprintf("at most %d%s", *hi, unit)
	default:
		return fmt.Sprintf("%d to %d%s", *lo, *hi, unit)
	}
}

func describeWindow(days *int) string {
	if days == nil {
		return ""
	}
	return fmt.Sprintf(" in the last %d days", *days)
}
