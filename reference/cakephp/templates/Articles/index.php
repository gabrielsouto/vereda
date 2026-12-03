<?php
/**
 * @var \App\View\AppView $this
 * @var iterable<\App\Model\Entity\Article> $articles
 */
$this->assign('title', 'Artigos');
?>
<h1>Artigos</h1>
<p><?= $this->Html->link('Novo artigo', ['action' => 'add']) ?></p>
<?php if ($this->Identity->isLoggedIn()): ?>
<p><?= $this->Html->link('Meus artigos', ['_name' => 'admin:articles:index']) ?></p>
<?php endif; ?>
<table>
    <thead>
        <tr><th>Título</th><th>Autor</th><th>Ações</th></tr>
    </thead>
    <tbody>
    <?php foreach ($articles as $article): ?>
        <tr>
            <td><?= $this->Html->link($article->title, ['_name' => 'articles:view', 'slug' => $article->slug]) ?></td>
            <td><?= h($article->user->email) ?></td>
            <td>
                <?= $this->Html->link('Editar', ['_name' => 'articles:edit', 'slug' => $article->slug]) ?>
                <?= $this->Form->create(null, ['url' => ['_name' => 'articles:delete', 'slug' => $article->slug, '_method' => 'POST']]) ?><?= $this->Form->button('Excluir', ['onclick' => "return confirm('Excluir este artigo?')"]) ?><?= $this->Form->end() ?>
            </td>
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
