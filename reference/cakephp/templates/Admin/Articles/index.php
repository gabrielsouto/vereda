<?php $this->assign('title', 'Meus artigos'); ?>
<h1>Meus artigos</h1>
<ul>
    <?php foreach ($articles as $article): ?>
    <li><?= $this->Html->link($article->title, ['_name' => 'admin:articles:view', 'slug' => $article->slug]) ?></li>
    <?php endforeach; ?>
    <?php if ($articles->isEmpty()): ?>
    <li>Você ainda não tem artigos.</li>
    <?php endif; ?>
</ul>
