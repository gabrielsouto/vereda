<?php $this->assign('title', 'Contato'); ?>
<h1>Contato</h1>
<?php if ($receipt = $contact->receipt()): ?>
<section id="contact-receipt" aria-label="Prévia do recibo">
    <h2>Prévia do recibo</h2>
    <dl>
        <dt>Nome</dt><dd id="receipt-name"><?= h($receipt['sender']['name']) ?></dd>
        <dt>E-mail</dt><dd id="receipt-email"><?= h($receipt['sender']['email']) ?></dd>
        <dt>Caracteres da mensagem</dt><dd id="receipt-message-chars"><?= h($receipt['message_chars']) ?></dd>
    </dl>
</section>
<?php endif; ?>
<?= $this->Form->create($contact, ['url' => '/contact']) ?>
    <fieldset>
        <legend>Remetente</legend>
        <?php foreach (array_intersect_key($contact->getError('sender'), array_flip(['_required', '_empty', 'object'])) as $message): ?>
            <div class="error-message" id="sender-error"><?= h($message) ?></div>
        <?php endforeach; ?>
        <?= $this->Form->control('sender.name', ['label' => 'Nome', 'type' => 'text', 'required' => true]) ?>
        <?= $this->Form->control('sender.email', ['label' => 'E-mail', 'type' => 'email', 'required' => true]) ?>
    </fieldset>
    <?= $this->Form->control('message', [
        'label' => 'Mensagem', 'type' => 'textarea', 'minlength' => 10, 'maxlength' => 500, 'required' => true,
    ]) ?>
    <?= $this->Form->button('Gerar prévia do recibo') ?>
<?= $this->Form->end() ?>
