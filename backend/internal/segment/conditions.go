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
func (*Everyone) describe() string { return "tüm kullanıcılar" }

type City struct {
	Type   string   `json:"type"`
	Op     string   `json:"op"` // in | not_in
	Values []string `json:"values"`
}

func (c *City) normalize() error {
	if c.Op != "in" && c.Op != "not_in" {
		return fmt.Errorf("şehir koşulunda geçersiz işlem %q", c.Op)
	}
	if len(c.Values) == 0 || len(c.Values) > len(Cities) {
		return errors.New("şehir listesi boş veya çok uzun")
	}
	var out []string
	for _, v := range c.Values {
		name, ok := CanonicalCity(v)
		if !ok {
			return fmt.Errorf("bilinmeyen şehir %q", v)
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
		return "şehri " + list + " olmayan"
	}
	return "şehri " + list + " olan"
}

type Gender struct {
	Type  string `json:"type"`
	Value string `json:"value"` // female | male
}

func (g *Gender) normalize() error {
	if g.Value != "female" && g.Value != "male" {
		return fmt.Errorf("geçersiz cinsiyet %q", g.Value)
	}
	return nil
}
func (g *Gender) sql(a *args) string { return "u.gender = " + a.bind(g.Value) }
func (g *Gender) describe() string {
	if g.Value == "female" {
		return "kadın"
	}
	return "erkek"
}

type Age struct {
	Type string `json:"type"`
	Min  *int   `json:"min"`
	Max  *int   `json:"max"`
}

func (c *Age) normalize() error { return checkRange("yaş", c.Min, c.Max, 0, 120) }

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

func (c *Age) describe() string { return describeRange(c.Min, c.Max, "", " yaş") }

// Event is about behaviour: did (or did not) do something in a time window.
type Event struct {
	Type       string  `json:"type"`
	Event      string  `json:"event"`
	Performed  bool    `json:"performed"`
	WithinDays *int    `json:"within_days"` // null = any time
	Category   *string `json:"category"`    // null = any category
	MinCount   int     `json:"min_count"`
}

var eventNames = map[string][2]string{ // performed, not performed
	"visit":       {"siteyi ziyaret eden", "siteyi ziyaret etmeyen"},
	"add_to_cart": {"sepete ürün ekleyen", "sepete ürün eklemeyen"},
	"purchase":    {"alışveriş yapan", "alışveriş yapmayan"},
}

// Categories maps a product category to its Turkish label.
var Categories = map[string]string{
	"electronics": "elektronik", "fashion": "giyim", "beauty": "kozmetik",
	"home": "ev ve yaşam", "sports": "spor", "books": "kitap",
}

func (e *Event) normalize() error {
	if _, ok := eventNames[e.Event]; !ok {
		return fmt.Errorf("bilinmeyen davranış %q", e.Event)
	}
	if e.Category != nil {
		if _, ok := Categories[*e.Category]; !ok {
			return fmt.Errorf("bilinmeyen kategori %q", *e.Category)
		}
	}
	if err := checkDays(e.WithinDays); err != nil {
		return err
	}
	if e.MinCount < 1 || e.MinCount > 1000 {
		return errors.New("davranış sayısı 1 ile 1000 arasında olmalı")
	}
	if !e.Performed && e.MinCount != 1 {
		return errors.New("'yapmadı' koşulunda sayı 1 olmalı")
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
	var p []string
	switch {
	case e.WithinDays != nil:
		p = append(p, fmt.Sprintf("son %d günde", *e.WithinDays))
	case !e.Performed:
		p = append(p, "hiç")
	}
	if e.MinCount > 1 {
		p = append(p, fmt.Sprintf("en az %d kez", e.MinCount))
	}
	if e.Category != nil {
		p = append(p, Categories[*e.Category]+" kategorisinde")
	}
	name := eventNames[e.Event][0]
	if !e.Performed {
		name = eventNames[e.Event][1]
	}
	return strings.Join(append(p, name), " ")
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
	return checkRange("harcama", c.Min, c.Max, 0, 100_000_000)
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
	prefix := "toplam harcaması "
	if c.WithinDays != nil {
		prefix = fmt.Sprintf("son %d gündeki harcaması ", *c.WithinDays)
	}
	return describeRange(c.Min, c.Max, prefix, " TL")
}

type Signup struct {
	Type       string `json:"type"`
	MinDaysAgo *int   `json:"min_days_ago"` // signed up at least this long ago
	MaxDaysAgo *int   `json:"max_days_ago"` // signed up within this many days
}

func (c *Signup) normalize() error {
	return checkRange("üyelik süresi", c.MinDaysAgo, c.MaxDaysAgo, 0, maxDays)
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
		return fmt.Sprintf("son %d günde üye olan", *c.MaxDaysAgo)
	case c.MaxDaysAgo == nil:
		return fmt.Sprintf("en az %d gündür üye olan", *c.MinDaysAgo)
	default:
		return fmt.Sprintf("%d ile %d gün önce üye olan", *c.MinDaysAgo, *c.MaxDaysAgo)
	}
}

func checkDays(d *int) error {
	if d != nil && (*d < 1 || *d > maxDays) {
		return fmt.Errorf("gün sayısı 1 ile %d arasında olmalı", maxDays)
	}
	return nil
}

func checkRange(name string, lo, hi *int, floor, ceil int) error {
	if lo == nil && hi == nil {
		return fmt.Errorf("%s koşulunda alt veya üst sınır gerekli", name)
	}
	for _, v := range []*int{lo, hi} {
		if v != nil && (*v < floor || *v > ceil) {
			return fmt.Errorf("%s değeri %d ile %d arasında olmalı", name, floor, ceil)
		}
	}
	if lo != nil && hi != nil && *lo > *hi {
		return fmt.Errorf("%s alt sınırı üst sınırdan büyük", name)
	}
	return nil
}

func describeRange(lo, hi *int, prefix, unit string) string {
	switch {
	case hi == nil:
		return fmt.Sprintf("%sen az %d%s", prefix, *lo, unit)
	case lo == nil:
		return fmt.Sprintf("%sen fazla %d%s", prefix, *hi, unit)
	default:
		return fmt.Sprintf("%s%d-%d%s", prefix, *lo, *hi, unit)
	}
}
