<?php
/**
 * @var \App\View\AppView $this
 * @var string $subject
 */
?>
<!DOCTYPE html>
<html lang="pt-BR">
<head><meta charset="utf-8"><title><?= h($subject) ?></title></head>
<body>
<?= $this->fetch('content') ?>
<hr>
<p>Vereda CMS</p>
</body>
</html>
