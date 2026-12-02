package bake

import "strings"

// Singular cobre as formas regulares do inglês usadas nos nomes de tabela do
// Cake: tags → tag, categories → category, boxes → box, users → user.
func Singular(plural string) string {
	switch {
	case strings.HasSuffix(plural, "ies"):
		return strings.TrimSuffix(plural, "ies") + "y"
	case strings.HasSuffix(plural, "xes"), strings.HasSuffix(plural, "ches"), strings.HasSuffix(plural, "shes"), strings.HasSuffix(plural, "sses"):
		return strings.TrimSuffix(plural, "es")
	case strings.HasSuffix(plural, "s") && !strings.HasSuffix(plural, "ss"):
		return strings.TrimSuffix(plural, "s")
	}
	return plural
}

// Camelize segue o Inflector::camelize do Cake: user_id → UserId.
func Camelize(s string) string {
	var b strings.Builder
	for _, part := range strings.Split(s, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// GoName segue a convenção do Go para siglas: id → ID, user_id → UserID.
func GoName(column string) string {
	parts := strings.Split(column, "_")
	for i, p := range parts {
		if p == "id" {
			parts[i] = "ID"
		} else if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// Humanize segue o Inflector::humanize do Cake, sem o sufixo _id, como os
// rótulos do Bake: title → Title, user_id → User.
func Humanize(column string) string {
	column = strings.TrimSuffix(column, "_id")
	parts := strings.Split(column, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// HumanizeFull segue o Inflector::humanize do Cake sem tirar o sufixo: user_id → User Id.
func HumanizeFull(column string) string {
	parts := strings.Split(column, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
