package content

import "testing"

// A link is allowed only if the brief has that link, not one that contains it.
func TestLinkIsNotGroundedByASubstring(t *testing.T) {
	brief := "Details: myshop.com/deals"
	for _, link := range []string{
		"shop.com",
		"myshop.co",
		"myshop.com/deal",
		"https://myshop.com.evil.example/deals",
		"myshop.com.evil.xyz",
	} {
		if is := Grounding(brief, nil, Draft{SMSBody: "Go to " + link}, []string{SMS}); !Blocking(is) {
			t.Errorf("%s passed", link)
		}
	}
}

func TestSameLinkWrittenDifferentlyPasses(t *testing.T) {
	for _, c := range []struct{ brief, copy string }{
		{"myshop.com", "https://www.MyShop.com/."},
		{"https://myshop.com/", "myshop.com"},
		{"Link: http://myshop.com/Deal?id=1.", "myshop.com/Deal?id=1!"},
		{"(see www.myshop.com/a, today)", "“https://myshop.com/a”"},
		{"myshop.com adresinde", "myshop.com'da ve myshop.com’da"},
		{"çiçek.com", "çiçek.com!"},
		{"myshop.com?", "Is it on myshop.com?"},
	} {
		if is := Grounding(c.brief, nil, Draft{SMSBody: c.copy}, []string{SMS}); Blocking(is) {
			t.Errorf("brief %q, copy %q: %v", c.brief, c.copy, is[0].Message)
		}
	}
}

func TestDifferentLinkBlocks(t *testing.T) {
	brief := "myshop.com/Deal?id=1 and çiçek.com"
	for _, link := range []string{
		"myshop.com",
		"myshop.com/deal?id=1",
		"myshop.com/Deal?id=2",
		"myshop.com/Deal",
		"myshop.com/Deal?id=1#x",
		"myshop.com:8080/Deal?id=1",
		"shop.myshop.com/Deal?id=1",
		"evilçiçek.com",
		"https://myshop.com@evil.example/Deal?id=1",
	} {
		if is := Grounding(brief, nil, Draft{SMSBody: "Go to " + link}, []string{SMS}); !Blocking(is) {
			t.Errorf("%s passed", link)
		}
	}
}
