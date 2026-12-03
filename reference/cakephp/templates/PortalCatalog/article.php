<?php
$this->assign('title', h($article['title']));
$this->assign('head', $this->Html->css('/portal/assets/catalog.css'));
$this->Breadcrumbs->add(h('Catálogo & pesquisa'), [
    '_name' => 'catalog:home',
    '?' => ['origem' => 'leitura & pesquisa'],
]);
$this->Breadcrumbs->add(h($article['title']), null, ['aria-current' => 'page']);
?>
<nav aria-label="Localização"><?= $this->Breadcrumbs->render() ?></nav>
<h1><?= h($article['title']) ?></h1>
<p class="catalog-label"><?= h($article['label']) ?></p>
