<?php
/**
 * @var \App\View\AppView $this
 * @var iterable<\App\Model\Entity\Article> $articles
 */
$this->assign('title', 'Artigos');
?>
<h1>Artigos</h1>
<p><?= $this->Html->link('Novo artigo', ['action' => 'add']) ?></p>
<table>
    <thead>
        <tr><th>Título</th><th>Autor</th></tr>
    </thead>
    <tbody>
    <?php foreach ($articles as $article): ?>
        <tr>
            <td><?= $this->Html->link($article->title, ['action' => 'view', $article->slug]) ?></td>
            <td><?= h($article->user->email) ?></td>
        </tr>
    <?php endforeach; ?>
    </tbody>
</table>
<ul class="pagination">
    <?= $this->Paginator->prev('« Anterior') ?>
    <?= $this->Paginator->numbers() ?>
    <?= $this->Paginator->next('Próxima »') ?>
</ul>
<p><?= $this->Paginator->counter('Página {{page}} de {{pages}}, {{count}} artigos no total') ?></p>
