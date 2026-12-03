<?php
/**
 * @var \App\View\AppView $this
 * @var string $name
 * @var list<array{id: int, title: string}> $articles
 */
?>
Olá, <?= $name ?>.

O catálogo tem <?= count($articles) ?> artigo(s):
<?php foreach ($articles as $article) : ?>
- #<?= $article['id'] ?> <?= $article['title'] ?>

<?php endforeach; ?>

A lista completa segue em anexo.
