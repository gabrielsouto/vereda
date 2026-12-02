package web

import (
	"net/http/httptest"
	"testing"
)

// Casos conferidos contra Controller::chooseViewClass() do CakePHP 5.4.5 com viewClasses() = [JsonView].
func TestWantsJSON(t *testing.T) {
	cases := []struct {
		accept string
		json   bool
	}{
		{"", false},
		{"*/*", false},
		{"application/json", true},
		{"application/json; charset=utf-8", true},
		{"text/html", false},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", false},
		{"text/html;q=0.9, application/json", true},
		{"text/html, application/json;q=0.9", false},
		{"text/plain, application/json;q=0.5", true},
		{"application/json;q=0", false},
		{"application/json, text/html", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		if c.accept != "" {
			r.Header.Set("Accept", c.accept)
		}
		if got := wantsJSON(r); got != c.json {
			t.Errorf("Accept %q: JSON = %v, esperava %v", c.accept, got, c.json)
		}
	}
}
