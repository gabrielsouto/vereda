<?php
/**
 * @var \App\View\AppView $this
 */
?>
<!DOCTYPE html>
<html lang="pt-BR">
<head>
    <meta charset="utf-8">
    <title><?= h($this->fetch('title')) ?> · CMS</title>
</head>
<body>
    <main><?= $this->Flash->render() ?><?= $this->fetch('content') ?></main>
</body>
</html>
