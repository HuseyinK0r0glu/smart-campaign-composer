package content

import "testing"

// The brief has 30 only as a number of days, so "30% off" is an invented discount.
func TestPercentageIsNotGroundedByAPlainNumber(t *testing.T) {
	brief := "Son 30 günde alışveriş yapanlara %10 indirim"
	for _, copyText := range []string{
		"Sana özel %30 indirim",
		"Sana özel % 30 indirim",
		"Sana özel 30% indirim",
		"Sana özel yüzde 30 indirim",
		"Yüzde 30 indirim",
		"A 30 percent discount for you",
		"A 30 per cent discount for you",
		"30 günde %30 indirim",
		"%10-30 indirim",
		"10-30% off",
	} {
		is := Grounding(brief, nil, Draft{SMSBody: copyText}, []string{SMS})
		if len(is) != 1 || is[0].Blocking {
			t.Errorf("want one warning for %q, got %v", copyText, is)
		}
	}
}

func TestPercentageSpellingsDoNotWarn(t *testing.T) {
	for _, c := range []struct{ brief, copy string }{
		{"Yüzde 10 indirim", "%10 indirim"},
		{"%10 indirim", "10% off, 10 percent, yüzde 10"},
		{"10 percent off", "%10 indirim"},
		{"%10'luk indirim", "% 10 indirim"},
		{"%10-20 indirim", "%20'ye varan indirim"},
		{"%10-%20 indirim", "%10 ile %20 arası"},
		{"10-20% off", "10% to 20% off"},
		{"%12,5 indirim", "12.5% off"},
		{"Son 30 %10 indirim", "30 gün, %10"},
		{"%10 indirim", "10 TL"}, // plain numbers stay lenient
		{"details: store.com/a%20b/7", "%s 7"},
	} {
		if is := Grounding(c.brief, []string{}, Draft{SMSBody: c.copy}, []string{SMS}); len(is) != 0 {
			t.Errorf("brief %q, copy %q: %v", c.brief, c.copy, is[0].Message)
		}
	}
}

func TestPercentageWarningInBothLanguages(t *testing.T) {
	is := Grounding("30 days", nil, Draft{SMSBody: "30% off"}, []string{SMS})
	if len(is) != 1 {
		t.Fatal(is)
	}
	if got, want := is[0].Message.In("en"), "Contains a percentage that is not in the brief: 30%. Check that it is correct."; got != want {
		t.Error(got)
	}
	if got, want := is[0].Message.In("tr"), "Brief'te geçmeyen bir yüzde içeriyor: %30. Doğruluğunu kontrol et."; got != want {
		t.Error(got)
	}
}
