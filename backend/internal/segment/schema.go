package segment

import (
	"maps"
	"slices"
)

type obj = map[string]any

func object(props obj) obj {
	return obj{
		"type": "object", "properties": props, "additionalProperties": false,
		"required": slices.Sorted(maps.Keys(props)),
	}
}

func enum(v ...string) obj { return obj{"type": "string", "enum": v} }
func nullable(s obj) obj   { return obj{"anyOf": []any{s, obj{"type": "null"}}} }
func typed(t string, p obj) obj {
	p["type"] = obj{"type": "string", "const": t}
	return object(p)
}

// JSONSchema is the structured-output schema for a Rule. It fixes the shape;
// value checks the schema language cannot express (ranges, city names) are in
// Validate, which always runs, whatever the schema promised.
func JSONSchema() map[string]any {
	integer := obj{"type": "integer"}
	condition := obj{"anyOf": []any{
		typed("everyone", obj{}),
		typed("city", obj{"op": enum("in", "not_in"), "values": obj{"type": "array", "items": obj{"type": "string"}}}),
		typed("gender", obj{"value": enum("female", "male")}),
		typed("age", obj{"min": nullable(integer), "max": nullable(integer)}),
		typed("event", obj{
			"event":       enum(slices.Sorted(maps.Keys(eventNames))...),
			"performed":   obj{"type": "boolean"},
			"within_days": nullable(integer),
			"category":    nullable(enum(slices.Sorted(maps.Keys(Categories))...)),
			"min_count":   integer,
		}),
		typed("total_spend", obj{"min": nullable(integer), "max": nullable(integer), "within_days": nullable(integer)}),
		typed("signup", obj{"min_days_ago": nullable(integer), "max_days_ago": nullable(integer)}),
	}}
	group := object(obj{"all_of": obj{"type": "array", "items": condition}})
	return object(obj{"any_of": obj{"type": "array", "items": group}})
}
