<?php
/**
 * @var \App\View\AppView $this
 * @var string $name
 * @var list<array{id: int, title: string}> $articles
 */
?>
<p>Olá, <?= h($name) ?>.</p>
<p>O catálogo tem <?= count($articles) ?> artigo(s):</p>
<ul>
<?php foreach ($articles as $article) : ?>
<li>#<?= $article['id'] ?> <?= h($article['title']) ?></li>
<?php endforeach; ?>
</ul>
<p>A lista completa segue em anexo.</p>
