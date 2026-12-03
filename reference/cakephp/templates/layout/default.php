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
    <?php if ($this->Identity->isLoggedIn()): ?><p class="session">Logado como <?= h($this->Identity->get('email')) ?> · <?= $this->Html->link('Sair', ['prefix' => false, 'controller' => 'Users', 'action' => 'logout']) ?></p><?php else: ?><p class="session"><?= $this->Html->link('Entrar', ['prefix' => false, 'controller' => 'Users', 'action' => 'login']) ?></p><?php endif; ?>
    <main><?= $this->Flash->render() ?><?= $this->fetch('content') ?></main>
</body>
</html>
