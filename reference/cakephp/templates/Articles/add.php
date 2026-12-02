<?php
/**
 * @var \App\View\AppView $this
 * @var \App\Model\Entity\Article $article
 * @var iterable<int, string> $users
 */
$this->assign('title', 'Novo artigo');
?>
<h1>Novo artigo</h1>
<?= $this->Form->create($article) ?>
    <?= $this->Form->control('title', ['label' => 'Título']) ?>
    <?= $this->Form->error('slug') ?>
    <?= $this->Form->control('user_id', ['label' => 'Autor', 'options' => $users, 'empty' => 'Escolha o autor']) ?>
    <?= $this->Form->control('tag_string', ['label' => 'Tags', 'type' => 'text']) ?>
    <?= $this->Form->button('Salvar artigo') ?>
<?= $this->Form->end() ?>
<p><?= $this->Html->link('Voltar para a lista', ['action' => 'index']) ?></p>
