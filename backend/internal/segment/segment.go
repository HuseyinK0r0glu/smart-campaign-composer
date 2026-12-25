// Package segment defines the audience rule language that sits between the LLM
// and the database.
//
// The model never produces SQL. It produces a Rule: a small, closed JSON
// language (an OR of ANDs over a fixed set of condition types). Parse rejects
// anything outside that language, and Compile turns a valid Rule into a WHERE
// clause in which every value is a bind parameter.
package segment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	maxGroups     = 5
	maxConditions = 8
	maxDays       = 3650
)

// Rule matches a user when at least one group matches (disjunctive normal form).
type Rule struct {
	AnyOf []Group `json:"any_of"`
}

// Group matches a user when all of its conditions match.
type Group struct {
	AllOf []Condition `json:"all_of"`
}

// spec is one condition type. Each type owns its validation, SQL and wording,
// so adding a type cannot leave one of the three behind.
type spec interface {
	// normalize validates the condition and canonicalizes its values in place.
	normalize() error
	sql(*args) string
	describe() string
}

// Condition is a tagged union over the spec types, discriminated by "type".
type Condition struct{ spec }

func (c Condition) MarshalJSON() ([]byte, error) { return json.Marshal(c.spec) }

func (c *Condition) UnmarshalJSON(b []byte) error {
	var tag struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(b, &tag); err != nil {
		return err
	}
	var s spec
	switch tag.Type {
	case "everyone":
		s = &Everyone{}
	case "city":
		s = &City{}
	case "gender":
		s = &Gender{}
	case "age":
		s = &Age{}
	case "event":
		s = &Event{}
	case "total_spend":
		s = &TotalSpend{}
	case "signup":
		s = &Signup{}
	default:
		return fmt.Errorf("bilinmeyen koşul tipi %q", tag.Type)
	}
	if err := strictDecode(b, s); err != nil {
		return fmt.Errorf("%s koşulu: %w", tag.Type, err)
	}
	c.spec = s
	return nil
}

// Parse decodes and validates untrusted rule JSON.
func Parse(raw []byte) (Rule, error) {
	var r Rule
	if err := strictDecode(raw, &r); err != nil {
		return Rule{}, fmt.Errorf("segment kuralı okunamadı: %w", err)
	}
	if err := r.Validate(); err != nil {
		return Rule{}, err
	}
	return r, nil
}

// Validate checks the rule and canonicalizes its values (e.g. city spelling).
func (r Rule) Validate() error {
	if len(r.AnyOf) == 0 {
		return errors.New("segment kuralı boş")
	}
	if len(r.AnyOf) > maxGroups {
		return fmt.Errorf("en fazla %d koşul grubu olabilir", maxGroups)
	}
	for _, g := range r.AnyOf {
		// An empty AND would match everyone. Targeting everyone must be explicit.
		if len(g.AllOf) == 0 {
			return errors.New("koşul grubu boş; herkesi hedeflemek için 'everyone' koşulu gerekir")
		}
		if len(g.AllOf) > maxConditions {
			return fmt.Errorf("bir grupta en fazla %d koşul olabilir", maxConditions)
		}
		for _, c := range g.AllOf {
			if c.spec == nil {
				return errors.New("boş koşul")
			}
			if err := c.normalize(); err != nil {
				return err
			}
			if _, ok := c.spec.(*Everyone); ok && len(g.AllOf) > 1 {
				return errors.New("'everyone' başka koşulla birlikte kullanılamaz")
			}
		}
	}
	return nil
}

// Compile returns a boolean SQL expression over the alias u (users) and its bind
// arguments. Placeholders start at $1.
func (r Rule) Compile() (string, []any, error) {
	if err := r.Validate(); err != nil {
		return "", nil, err
	}
	a := &args{}
	groups := make([]string, len(r.AnyOf))
	for i, g := range r.AnyOf {
		conds := make([]string, len(g.AllOf))
		for j, c := range g.AllOf {
			conds[j] = c.sql(a)
		}
		groups[i] = "(" + strings.Join(conds, " AND ") + ")"
	}
	return "(" + strings.Join(groups, " OR ") + ")", a.vals, nil
}

// Describe returns the rule in plain Turkish: one list of phrases per group.
func (r Rule) Describe() [][]string {
	out := make([][]string, len(r.AnyOf))
	for i, g := range r.AnyOf {
		for _, c := range g.AllOf {
			out[i] = append(out[i], c.describe())
		}
	}
	return out
}

// args collects bind values and hands out their placeholders.
type args struct{ vals []any }

func (a *args) bind(v any) string {
	a.vals = append(a.vals, v)
	return fmt.Sprintf("$%d", len(a.vals))
}

func strictDecode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("beklenmeyen ek veri")
	}
	return nil
}
