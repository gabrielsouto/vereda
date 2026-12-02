<?php
/**
 * @var \App\View\AppView $this
 */
$this->assign('title', 'Entrar');
?>
<div class="users form">
    <h3>Entrar</h3>
    <?= $this->Form->create() ?>
        <fieldset>
            <legend>Informe seu e-mail e sua senha</legend>
            <?= $this->Form->control('email', ['label' => 'E-mail', 'required' => true]) ?>
            <?php // O FormHelper repõe a senha digitada depois de um erro; aqui ela volta vazia, como no Go. ?>
            <?= $this->Form->control('password', ['label' => 'Senha', 'required' => true, 'value' => '']) ?>
        </fieldset>
        <?= $this->Form->button('Entrar') ?>
    <?= $this->Form->end() ?>
</div>
