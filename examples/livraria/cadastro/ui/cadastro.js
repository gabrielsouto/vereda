"use strict";

const byID = id => document.getElementById(id);
const ficha = byID("ficha");
const conteudo = byID("ficha-conteudo");
let recursos, escrita;
let paginaPrincipal = 1;
let consultaAtual = 0;
let fichaAtual = 0;
let campoAtual = 0;

function node(tag, texto, classe) {
  const elemento = document.createElement(tag);
  if (texto !== undefined) elemento.textContent = texto;
  if (classe) elemento.className = classe;
  return elemento;
}

function botao(texto, clicar, classe) {
  const elemento = node("button", texto, classe);
  elemento.type = "button";
  elemento.addEventListener("click", clicar);
  return elemento;
}

async function api(path, method = "GET", value) {
  const opts = { method, headers: { Accept: "application/json" } };
  if (value !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(value);
  }
  const response = await fetch(path, opts);
  if (response.status === 204) return null;
  const data = await response.json();
  if (response.ok) return data;
  const mensagens = data.errors && Object.entries(data.errors).map(([campo, erros]) => {
    const rotulo = [...recursos.values()].flatMap(recurso => recurso.campos)
      .find(item => item.nome === campo)?.rotulo ?? ({ autor_ids: "Autores", itens: "Itens" }[campo] || campo);
    return rotulo + " — " + Object.values(erros).join(". ");
  });
  throw new Error(mensagens?.join("\n") || data.error || `Erro HTTP ${response.status}`);
}

function selecionado() {
  return recursos.get(location.hash.slice(1)) || recursos.get("livros");
}

function nome(registro) {
  return registro.titulo || registro.nome || registro.numero || `Registro ${registro.id}`;
}

function mostrarValor(campo, value) {
  if (value === null) return "—";
  if (campo.tipo === "decimal") return "R$ " + value.replace(".", ",");
  if (campo.tipo === "data") return value.replace("T", " ");
  return String(value);
}

function preencherTabela(container, recurso, registros, voltar) {
  if (registros.length === 0) {
    container.replaceChildren(node("p", "Nenhum registro.", "empty"));
    return;
  }
  const table = node("table");
  const linha = table.createTHead().insertRow();
  const campos = [{ nome: "id", rotulo: "ID", tipo: "id" }, ...recurso.campos];
  for (const campo of campos) {
    const coluna = node("th", campo.rotulo);
    coluna.scope = "col";
    linha.append(coluna);
  }
  const ultima = node("th", "Ficha");
  ultima.scope = "col";
  linha.append(ultima);
  const corpo = table.createTBody();
  for (const registro of registros) {
    const linha = corpo.insertRow();
    for (const campo of campos) {
      linha.insertCell().textContent = mostrarValor(campo, registro[campo.nome]);
    }
    linha.insertCell().append(botao("Abrir", () => abrir(recurso, registro.id, voltar), "record-link"));
  }
  container.replaceChildren(table);
}

function paginacao(container, paging, ir) {
  const { currentPage, pageCount, hasPrevPage, hasNextPage } = paging;
  const anterior = botao("Anterior", () => ir(currentPage - 1));
  const proxima = botao("Próxima", () => ir(currentPage + 1));
  anterior.disabled = !hasPrevPage;
  proxima.disabled = !hasNextPage;
  container.replaceChildren(anterior, node("span", `Página ${currentPage} de ${pageCount}`), proxima);
}

async function listar() {
  const consulta = ++consultaAtual;
  const recurso = selecionado();
  byID("titulo").textContent = recurso.rotulo;
  byID("status").textContent = "Carregando registros…";
  byID("novo").disabled = !escrita;
  byID("tabela").replaceChildren();
  byID("paginas").replaceChildren();
  byID("contagem").textContent = "";
  for (const link of byID("recursos").children) {
    if (link.hash === "#" + recurso.nome) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  try {
    const { registros, paging } = await api(`/api/${recurso.nome}?page=${paginaPrincipal}`);
    if (consulta !== consultaAtual) return;
    preencherTabela(byID("tabela"), recurso, registros);
    byID("contagem").textContent = `${paging.totalCount} ${paging.totalCount === 1 ? "registro" : "registros"}`;
    byID("status").textContent = "";
    paginacao(byID("paginas"), paging, pagina => { paginaPrincipal = pagina; listar(); });
  } catch (error) {
    if (consulta === consultaAtual) byID("status").textContent = error.message;
  }
}

function iniciarFicha(titulo) {
  byID("ficha-titulo").textContent = titulo;
  conteudo.replaceChildren(node("p", "Carregando…"));
  if (!ficha.open) ficha.showModal();
  return ++fichaAtual;
}

async function abrir(recurso, id, voltar) {
  const consulta = iniciarFicha(`${recurso.rotulo} · ${id}`);
  try {
    const registro = await api(`/api/${recurso.nome}/${id}`);
    if (consulta !== fichaAtual || !ficha.open) return;
    const dados = node("dl");
    for (const campo of recurso.campos) {
      dados.append(node("dt", campo.rotulo), node("dd", mostrarValor(campo, registro[campo.nome])));
    }
    const acoes = node("div", undefined, "actions");
    const anteriores = voltar && botao("Voltar", voltar);
    if (anteriores) acoes.append(anteriores);
    if (escrita) {
      acoes.append(botao("Editar", () => editar(recurso, registro), "primary"));
      const excluir = botao("Excluir", async () => {
        if (!confirm(`Excluir ${nome(registro)}?`)) return;
        excluir.disabled = true;
        aviso.textContent = "";
        try {
          await api(`/api/${recurso.nome}/${id}`, "DELETE");
          ficha.close();
          paginaPrincipal = 1;
          await listar();
        } catch (error) {
          aviso.textContent = error.message;
          excluir.disabled = false;
        }
      }, "danger");
      acoes.append(excluir);
    }
    const relacoes = node("div", undefined, "relation-list");
    for (const relacao of recurso.relacoes) {
      relacoes.append(botao(relacao.rotulo, () => relacionados(recurso, id, relacao)));
    }
    const aviso = node("p", "", "error");
    aviso.setAttribute("role", "alert");
    conteudo.replaceChildren(dados, node("strong", "Relacionamentos"), relacoes, aviso, acoes);
  } catch (error) {
    if (consulta === fichaAtual) conteudo.replaceChildren(node("p", error.message, "error"));
  }
}

async function relacionados(origem, id, relacao, pagina = 1) {
  const consulta = iniciarFicha(relacao.rotulo);
  const voltar = () => abrir(origem, id);
  const recurso = recursos.get(relacao.destino);
  try {
    const page = relacao.muitas ? `?page=${pagina}` : "";
    const dados = await api(`/api/${origem.nome}/${id}/relacoes/${relacao.nome}${page}`);
    if (consulta !== fichaAtual || !ficha.open) return;
    const tabela = node("div", undefined, "table-wrap");
    const acoes = node("div", undefined, "pagination");
    const repetir = () => relacionados(origem, id, relacao, pagina);
    preencherTabela(tabela, recurso, relacao.muitas ? dados.registros : dados ? [dados] : [], repetir);
    if (relacao.muitas) paginacao(acoes, dados.paging, p => relacionados(origem, id, relacao, p));
    conteudo.replaceChildren(botao("Voltar", voltar), tabela, acoes);
  } catch (error) {
    if (consulta === fichaAtual) conteudo.replaceChildren(botao("Voltar", voltar), node("p", error.message, "error"));
  }
}

function campoEditor(campo, valor) {
  const holder = node("div", undefined, "field");
  const input = node("input");
  input.id = `campo-${++campoAtual}`;
  input.required = !campo.opcional;
  input.value = valor ?? "";
  if (campo.limite) input.maxLength = campo.limite;
  if (campo.tipo === "id" || campo.tipo === "inteiro") {
    input.type = "number";
    input.min = "1";
    input.max = "2147483647";
    input.step = "1";
    input.value = valor ?? "";
  } else if (campo.tipo === "data") {
    input.type = "datetime-local";
    input.step = "1";
    input.value = valor ?? "";
  } else if (campo.tipo === "digitos") {
    input.inputMode = "numeric";
    input.pattern = `[0-9]{${campo.limite}}`;
  } else if (campo.tipo === "decimal") {
    input.inputMode = "decimal";
    input.placeholder = "0.00";
  }
  const label = node("label", campo.rotulo);
  label.htmlFor = input.id;
  holder.append(label, input);
  if (campo.destino) {
    const dica = node("small", "Informe o ID do cadastro relacionado.");
    let consulta = 0;
    const verificar = async () => {
      const atual = ++consulta;
      dica.textContent = "Informe o ID do cadastro relacionado.";
      if (!input.value || !input.validity.valid) return;
      try {
        const registro = await api(`/api/${campo.destino}/${Number(input.value)}`);
        if (atual === consulta) dica.textContent = nome(registro);
      } catch (error) {
        if (atual === consulta) dica.textContent = error.message;
      }
    };
    input.addEventListener("change", verificar);
    holder.append(dica);
    if (input.value) verificar();
  }
  const ler = () => {
    if (campo.tipo === "id" || campo.tipo === "inteiro") return input.value === "" ? null : Number(input.value);
    if (campo.tipo === "data" && input.value.length === 16) return input.value + ":00";
    return campo.tipo === "decimal" ? input.value.trim().replace(",", ".") : input.value;
  };
  return { holder, ler };
}

function editorColecao(recurso, registro) {
  const autores = recurso.nome === "livros";
  const fieldset = node("fieldset");
  const lista = node("div", undefined, "nested");
  const linhas = new Map();
  const adicionar = (id, quantidade) => {
    const linha = node("div", undefined, "nested-row");
    const chave = campoEditor({ tipo: "id", destino: autores ? "autores" : "livros", rotulo: autores ? "Autor" : "Livro" }, id);
    linha.append(chave.holder);
    const qtd = autores ? null : campoEditor({ tipo: "inteiro", rotulo: "Quantidade" }, quantidade ?? 1);
    if (qtd) linha.append(qtd.holder);
    linha.append(botao("Remover", () => { linhas.delete(linha); linha.remove(); }));
    lista.append(linha);
    linhas.set(linha, () => autores ? chave.ler() : { livro_id: chave.ler(), quantidade: qtd.ler() });
  };
  fieldset.append(node("legend", autores ? "Autores" : "Itens do pedido"), lista,
    botao(autores ? "Adicionar autor" : "Adicionar item", () => adicionar()));
  if (autores) {
    for (const id of registro?.autor_ids ?? []) adicionar(id);
  } else {
    for (const item of registro?.itens ?? []) adicionar(item.livro_id, item.quantidade);
  }
  return { fieldset, nome: autores ? "autor_ids" : "itens", ler: () => [...linhas.values()].map(fn => fn()) };
}

function editar(recurso, registro) {
  iniciarFicha(registro ? `Editar · ${nome(registro)}` : `Novo registro · ${recurso.rotulo}`);
  const form = node("form", undefined, "editor");
  const campos = node("div", undefined, "fields");
  const entradas = new Map();
  for (const campo of recurso.campos) {
    const editor = campoEditor(campo, registro?.[campo.nome]);
    campos.append(editor.holder);
    entradas.set(campo.nome, editor.ler);
  }
  form.append(campos);
  if (["livros", "pedidos"].includes(recurso.nome)) {
    const colecao = editorColecao(recurso, registro);
    form.append(colecao.fieldset);
    entradas.set(colecao.nome, colecao.ler);
  }
  const erro = node("p", "", "error");
  erro.setAttribute("role", "alert");
  const acoes = node("div", undefined, "actions");
  const salvar = node("button", "Salvar", "primary");
  salvar.type = "submit";
  if (registro) acoes.append(botao("Voltar", () => abrir(recurso, registro.id)));
  acoes.append(salvar);
  form.append(erro, acoes);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    erro.textContent = "";
    salvar.disabled = true;
    const dados = Object.fromEntries([...entradas].map(([campo, ler]) => [campo, ler()]));
    try {
      const salvo = await api(`/api/${recurso.nome}${registro ? "/" + registro.id : ""}`, registro ? "PUT" : "POST", dados);
      await listar();
      await abrir(recurso, salvo.id);
    } catch (error) {
      erro.textContent = error.message;
      salvar.disabled = false;
    }
  });
  conteudo.replaceChildren(form);
}

async function iniciar() {
  try {
    const catalogo = await api("/api/catalogo");
    recursos = new Map(catalogo.recursos.map(recurso => [recurso.nome, recurso]));
    escrita = catalogo.escrita;
    byID("leitura").hidden = escrita;
    for (const recurso of recursos.values()) {
      const link = node("a", recurso.rotulo);
      link.href = "#" + recurso.nome;
      byID("recursos").append(link);
    }
    byID("novo").addEventListener("click", () => editar(selecionado()));
    addEventListener("hashchange", () => { paginaPrincipal = 1; listar(); });
    await listar();
  } catch (error) {
    byID("status").textContent = error.message;
  }
}

iniciar();
