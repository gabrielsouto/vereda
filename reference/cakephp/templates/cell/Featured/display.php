<section id="featured-article">
  <?= $this->element('featured_label') ?>
  <p class="article-title"><?= h($article?->title ?? 'Sem artigo em destaque') ?></p>
</section>
