<?php
/**
 * @var \App\View\AppView $this
 */
$this->assign('title', 'Recurso não encontrado');
?>
<h1>Recurso não encontrado</h1>
<p><?= $this->Html->link('Voltar para a lista', ['controller' => 'Articles', 'action' => 'index']) ?></p>
