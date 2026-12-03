<!DOCTYPE html>
<html lang="pt-BR">
<head><meta charset="utf-8"><title><?= $this->fetch('title') ?> · Sala de leitura</title></head>
<body>
<main id="reading-room"><?= $this->fetch('content') ?></main>
<aside id="reading-sidebar">
  <h2><?= $this->fetch('sidebar-title', 'Seleção da redação') ?></h2>
  <?= $this->cell('Featured')->render() ?>
</aside>
</body>
</html>
