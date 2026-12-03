package text

import "testing"

func TestConvencoesInglesas(t *testing.T) {
	for _, pair := range []noun{
		{"article", "articles"}, {"blog_category", "blog_categories"}, {"day", "days"},
		{"box", "boxes"}, {"class", "classes"}, {"person", "people"},
		{"Child", "Children"}, {"STATUS", "STATUSES"}, {"analysis", "analyses"},
		{"news", "news"}, {"BlogCategory", "BlogCategories"}, {"", ""},
	} {
		if got := Pluralize(pair.singular); got != pair.plural {
			t.Errorf("Pluralize(%q) = %q, esperava %q", pair.singular, got, pair.plural)
		}
		if got := Singularize(pair.plural); got != pair.singular {
			t.Errorf("Singularize(%q) = %q, esperava %q", pair.plural, got, pair.singular)
		}
	}
	if got := Camelize("época__ação"); got != "ÉpocaAção" {
		t.Errorf("Camelize com Unicode = %q", got)
	}
}
