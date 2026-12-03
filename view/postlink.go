package view

import (
	"crypto/sha256"
	"encoding/hex"
	"html/template"
)

// postLink equivale a $this->Form->postLink($title, $url, ['confirm' => $confirm]):
// um formulário oculto com POST e um link que pede confirmação e o envia.
// Serve para ações que mudam dados, como excluir, sem usar GET.
func postLink(title, url, confirm string) template.HTML {
	return postLinkWithToken(title, url, confirm, "")
}

func postLinkWithToken(title, url, confirm, token string) template.HTML {
	sum := sha256.Sum256([]byte(url))
	name := "post_" + hex.EncodeToString(sum[:8])
	return template.HTML(`<form name="` + name + `" style="display:none;" method="post" action="` + esc(url) + `">` + string(hiddenToken("_csrfToken", token)) + `</form>` +
		`<a href="#" data-confirm-message="` + esc(confirm) + `" onclick="if (confirm(this.dataset.confirmMessage)) { document.` +
		name + `.submit(); } event.returnValue = false; return false;">` + esc(title) + `</a>`)
}
