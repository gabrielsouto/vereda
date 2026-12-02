package text

import "testing"

// Resultados de Cake\Utility\Text::slug() no CakePHP 5.4.5 com PHP 8.2.23 e intl.
func TestSlugComoCake(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Roteiro da Água!", "Roteiro-da-Agua"},
		{"Pão de queijo & café", "Pao-de-queijo-cafe"},
		{"  --Olá, mundo--  ", "Ola-mundo"},
		{"Ação nº 3: 50% off", "Acao-n-3-50-off"},
		{"Straße Ærø Œuvre Łódź", "Strasse-AEro-OEuvre-Lodz"},
		{"Crème brûlée", "Creme-brulee"},
		{"Mapa da feira", "Mapa-da-feira"},
		{"Ünïcödé €uro", "Unicode-uro"},
		{"a b\tc", "a-b-c"},
		{"1º de dezembro", "1-de-dezembro"},
		{"d’água", "d-agua"},
		{"1990–2000", "1990-2000"},
		{"Olá… mundo", "Ola-mundo"},
		{"«Aspas» e “citações”", "Aspas-e-citacoes"},
		{"© 2026 ®", "C-2026-R"},
		{"½ xícara", "1-2-xicara"},
		{"x × y", "x-y"},
		{"Ação — reação", "Acao-reacao"},
		{"über_cool", "uber-cool"},
		{"São Paulo · SP", "Sao-Paulo-SP"},
		{"Fábrica¿de¡ideias", "Fabrica-de-ideias"},
		{"50°C", "50C"},
		{"R$ 10,00", "R-10-00"},
		{"Ğüzel Şehir İstanbul", "Guzel-Sehir-Istanbul"},
		{"Hà Nội", "Ha-Noi"},
		{"Ỳ ẞ", "Y-SS"},
	}
	for _, c := range cases {
		if got := Slug(c.in); got != c.want {
			t.Errorf("Slug(%q) = %q, o Cake devolve %q", c.in, got, c.want)
		}
	}
}

// Diferença conhecida: o Cake translitera outros alfabetos com Any-Latin
// ("日本語のタイトル" vira "ri-ben-yunotaitoru"). Aqui só vale o filtro
// [\u0080-翿]: sobra o ideograma 語 (U+8A9E), que está acima da faixa.
func TestSlugSemTransliteracaoDeOutrosAlfabetos(t *testing.T) {
	if got := Slug("日本語のタイトル"); got != "語" {
		t.Fatalf("Slug devolveu %q", got)
	}
}
