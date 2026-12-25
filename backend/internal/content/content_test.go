package content

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	v := Vars{FirstName: "Ayşe", LastName: "Kaya", City: "İzmir"}
	if got := Render("Merhaba {{first_name}} {{ last_name }}, {{city}}!", v); got != "Merhaba Ayşe Kaya, İzmir!" {
		t.Fatal(got)
	}
	if got := Render("Merhaba {{first_name}}", Vars{}); got != "Merhaba "+NameFallback {
		t.Fatal(got)
	}
	if got := Render("{{first_name}}", Vars{FirstName: "{{city}}", City: "X"}); got != "{{city}}" {
		t.Fatalf("values must not be expanded again, got %q", got)
	}
}

func TestSMSLimitAppliesAfterPersonalization(t *testing.T) {
	body := "{{first_name}}" + strings.Repeat("ş", 152)
	d := Draft{SMSBody: body}
	if is := Validate(d, []string{SMS}, Vars{FirstName: "Muhammed"}); len(is) != 0 { // 8 + 152 = 160
		t.Fatalf("exactly 160 must pass: %v", is)
	}
	if is := Validate(d, []string{SMS}, Vars{FirstName: "Muhammedi"}); !Blocking(is) {
		t.Fatal("161 characters must be rejected")
	}
}

func TestValidate(t *testing.T) {
	ok := Draft{"Merhaba", "Konu", "Gövde"}
	cases := map[string]struct {
		d     Draft
		ch    []string
		field string // "" = valid
	}{
		"valid":                {ok, Channels, ""},
		"unused channel":       {Draft{SMSBody: "x"}, []string{SMS}, ""},
		"empty sms":            {Draft{"", "Konu", "Gövde"}, Channels, "sms_body"},
		"subject 80":           {Draft{"x", strings.Repeat("a", 80), "x"}, Channels, ""},
		"subject 81":           {Draft{"x", strings.Repeat("a", 81), "x"}, Channels, "email_subject"},
		"subject newline":      {Draft{"x", "a\nBcc: b", "x"}, Channels, "email_subject"},
		"unknown variable":     {Draft{"{{phone}}", "a", "x"}, Channels, "sms_body"},
		"unclosed placeholder": {Draft{"{{first_name", "a", "x"}, Channels, "sms_body"},
		"control character":    {Draft{"a\x00", "a", "x"}, Channels, "sms_body"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			is := Validate(c.d, c.ch, Vars{FirstName: "Ali"})
			if c.field == "" && len(is) > 0 {
				t.Fatalf("unexpected issues: %v", is)
			}
			if c.field != "" && (len(is) == 0 || is[0].Field != c.field) {
				t.Fatalf("want an issue on %s, got %v", c.field, is)
			}
		})
	}
}

func TestNormalizeComposesUnicode(t *testing.T) {
	if got := (Draft{SMSBody: " s\u0327 "}).Normalize().SMSBody; got != "ş" {
		t.Fatalf("%q", got)
	}
}

func TestGrounding(t *testing.T) {
	brief := "Sepette bırakanlara %30 indirim, detay: magaza.com/firsat"
	if is := Grounding(brief, nil, Draft{SMSBody: "%30 indirim! magaza.com/firsat."}, []string{SMS}); len(is) != 0 {
		t.Fatalf("faithful copy flagged: %v", is)
	}
	if is := Grounding(brief, nil, Draft{SMSBody: "%50 indirim"}, []string{SMS}); len(is) != 1 || is[0].Blocking {
		t.Fatalf("invented discount must warn: %v", is)
	}
	for _, l := range []string{"https://evil.example/x", "evil.com", "www.evil.xyz", "bit.ly/abc"} {
		if is := Grounding(brief, nil, Draft{SMSBody: "Tıkla " + l}, []string{SMS}); !Blocking(is) {
			t.Errorf("invented link %s must block: %v", l, is)
		}
		if is := Grounding(brief, []string{l}, Draft{SMSBody: "Tıkla " + l}, []string{SMS}); Blocking(is) {
			t.Errorf("a link the marketer added must pass: %v", is)
		}
	}
}
