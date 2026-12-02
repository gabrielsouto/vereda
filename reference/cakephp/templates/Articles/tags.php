<?php
/**
 * @var \App\View\AppView $this
 * @var iterable<\App\Model\Entity\Article> $articles
 * @var array<string> $tags
 */
$this->assign('title', 'Artigos por tag');
?>
<h1>Artigos com as tags <?= $tags ? h(implode(', ', $tags)) : '(nenhuma)' ?></h1>
<table>
    <thead>
        <tr><th>Título</th><th>Autor</th><th>Tags</th></tr>
    </thead>
    <tbody>
    <?php foreach ($articles as $article): ?>
        <tr>
            <td><?= $this->Html->link($article->title, ['_name' => 'articles:view', 'slug' => $article->slug]) ?></td>
            <td><?= h($article->user->email) ?></td>
            <td><?= h($article->tag_string) ?></td>
        </tr>
    <?php endforeach; ?>
    </tbody>
</table>
<p><?= $this->Html->link('Voltar para a lista', ['action' => 'index']) ?></p>
