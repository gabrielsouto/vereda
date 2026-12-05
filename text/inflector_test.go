package text

import "testing"

// Os valores esperados são os do Inflector do CakePHP 5.4.5.
func TestInflectorComoCake(t *testing.T) {
	for _, c := range []struct{ name, got, want string }{
		{"underscore", Underscore("UserProfile"), "user_profile"},
		{"underscore sigla", Underscore("HTTPClient"), "h_t_t_p_client"},
		{"dasherize", Dasherize("UserProfile"), "user-profile"},
		{"dasherize snake", Dasherize("user_profile"), "user-profile"},
		{"humanize", Humanize("posts_tags"), "Posts Tags"},
		{"tableize", Tableize("UserProfile"), "user_profiles"},
		{"classify", Classify("user_profiles"), "UserProfile"},
		{"variable", Variable("user_profile"), "userProfile"},
		{"variable camel", Variable("UserProfile"), "userProfile"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, esperado %q", c.name, c.got, c.want)
		}
	}
}
