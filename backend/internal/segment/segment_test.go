package segment

import (
	"strings"
	"testing"
)

func TestParseAcceptsAndCanonicalizes(t *testing.T) {
	r, err := Parse([]byte(`{"any_of":[{"all_of":[
		{"type":"city","op":"in","values":["istanbul","ISTANBUL","izmir"]},
		{"type":"event","event":"add_to_cart","performed":true,"within_days":30,"category":null,"min_count":1},
		{"type":"event","event":"purchase","performed":false,"within_days":30,"category":null,"min_count":1}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.Describe("en")[0], " | ")
	want := "lives in Istanbul, Izmir | added to cart in the last 30 days | did not make a purchase in the last 30 days"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	got = strings.Join(r.Describe("tr")[0], " | ")
	want = "şehri İstanbul, İzmir olan | son 30 günde sepete ürün ekleyen | son 30 günde alışveriş yapmayan"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestParseRejectsAnythingOutsideTheLanguage(t *testing.T) {
	group := func(c string) string { return `{"any_of":[{"all_of":[` + c + `]}]}` }
	cases := map[string]string{
		"not json":              `SELECT * FROM users`,
		"trailing data":         group(`{"type":"everyone"}`) + `{}`,
		"empty rule":            `{"any_of":[]}`,
		"empty group":           `{"any_of":[{"all_of":[]}]}`,
		"null condition":        group(`null`),
		"unknown type":          group(`{"type":"raw_sql","sql":"1=1"}`),
		"unknown rule key":      `{"any_of":[{"all_of":[{"type":"everyone"}]}],"sql":"1=1"}`,
		"unknown condition key": group(`{"type":"gender","value":"male","ignore_consent":true}`),
		"sql in city":           group(`{"type":"city","op":"in","values":["x'); DROP TABLE users;--"]}`),
		"bad op":                group(`{"type":"city","op":"= 1 OR","values":["Ankara"]}`),
		"no cities":             group(`{"type":"city","op":"in","values":[]}`),
		"bad event":             group(`{"type":"event","event":"login","performed":true,"within_days":3,"category":null,"min_count":1}`),
		"bad category":          group(`{"type":"event","event":"visit","performed":true,"within_days":3,"category":"guns","min_count":1}`),
		"zero days":             group(`{"type":"event","event":"visit","performed":true,"within_days":0,"category":null,"min_count":1}`),
		"zero count":            group(`{"type":"event","event":"visit","performed":true,"within_days":3,"category":null,"min_count":0}`),
		"ambiguous not-n-times": group(`{"type":"event","event":"visit","performed":false,"within_days":3,"category":null,"min_count":3}`),
		"unbounded age":         group(`{"type":"age","min":null,"max":null}`),
		"inverted age":          group(`{"type":"age","min":40,"max":20}`),
		"everyone plus filter":  group(`{"type":"everyone"},{"type":"gender","value":"male"}`),
		"string number":         group(`{"type":"age","min":"18","max":null}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(raw)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestCompileBindsEveryValue(t *testing.T) {
	r, err := Parse([]byte(`{"any_of":[
		{"all_of":[{"type":"city","op":"not_in","values":["Ankara"]},{"type":"age","min":18,"max":25}]},
		{"all_of":[{"type":"total_spend","min":5000,"max":null,"within_days":90}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	sql, args, err := r.Compile()
	if err != nil {
		t.Fatal(err)
	}
	for _, literal := range []string{"Ankara", "5000", "18", "90"} {
		if strings.Contains(sql, literal) {
			t.Errorf("value %s leaked into SQL text: %s", literal, sql)
		}
	}
	if len(args) != 5 {
		t.Errorf("want 5 bind args, got %v", args)
	}
	if !strings.Contains(sql, ") OR (") {
		t.Errorf("groups must be OR-ed: %s", sql)
	}
}
