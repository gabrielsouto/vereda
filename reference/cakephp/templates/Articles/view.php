<?php
/**
 * @var \App\View\AppView $this
 * @var \App\Model\Entity\Article $article
 */
$this->assign('title', $article->title);
?>
<h1><?= h($article->title) ?></h1>
<p>Por <?= h($article->user->email) ?></p>
<?php if (!empty($article->tags)): ?>
<p>Tags:<?php foreach ($article->tags as $tag): ?> <?= $this->Html->link($tag->title, ['action' => 'tags', $tag->title]) ?><?php endforeach; ?></p>
<?php endif; ?>
<p><?= $this->Html->link('Voltar para a lista', ['action' => 'index']) ?></p>
