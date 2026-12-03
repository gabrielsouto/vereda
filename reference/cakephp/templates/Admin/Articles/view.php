<?php $this->assign('title', $article->title); ?>
<h1><?= h($article->title) ?></h1>
<p><?= $this->Html->link('Meus artigos', ['_name' => 'admin:articles:index']) ?></p>
