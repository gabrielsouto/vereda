<?php
/**
 * @var \App\View\AppView $this
 * @var \App\Model\Entity\Article $article
 */
$this->assign('title', $article->title);
?>
<h1><?= h($article->title) ?></h1>
<p>Por <?= h($article->user->email) ?></p>
<p><?= $this->Html->link('Voltar para a lista', ['action' => 'index']) ?></p>
