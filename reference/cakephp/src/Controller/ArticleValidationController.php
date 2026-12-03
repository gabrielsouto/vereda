<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\View\JsonView;
use stdClass;

final class ArticleValidationController extends AppController
{
    public function create(): void
    {
        $this->validateDraft('create');
    }

    public function edit(string $slug): void
    {
        $article = $this->fetchTable('Articles')->findBySlug($slug)->first();
        if ($article === null) {
            $this->json(['error' => 'Recurso não encontrado'], 404);

            return;
        }
        $this->Authorization->authorize($article, 'edit');
        $this->validateDraft('edit', ['previousTitle' => $article->title]);
    }

    public function import(): void
    {
        $this->validateDraft('import');
    }

    private function validateDraft(string $scenario, array $context = []): void
    {
        // Preserva a diferença entre [] e {} na entrada JSON.
        $body = (string)$this->request->getBody();
        $raw = json_decode($body);
        if (!$raw instanceof stdClass && trim($body) !== 'null') {
            $this->json(['error' => 'JSON inválido'], 400);

            return;
        }
        $data = (array)$raw;
        $invalidEntries = [];
        if ($scenario === 'import' && is_array($data['entries'] ?? null)) {
            foreach ($data['entries'] as $index => $entry) {
                if (!$entry instanceof stdClass) {
                    $invalidEntries[$index] = $entry === null
                        ? ['_empty' => 'Informe um artigo']
                        : ['object' => 'Informe um objeto'];
                    // Mantém o índice ao entregar apenas objetos ao addNestedMany.
                    $entry = new stdClass();
                }
                $data['entries'][$index] = (array)$entry;
            }
        }
        $validator = $this->fetchTable('Articles')->getValidator('preview' . ucfirst($scenario));
        $errors = $validator->validate($data, $scenario !== 'edit', $context);
        foreach ($invalidEntries as $index => $rules) {
            $errors['entries'][$index] = $rules;
        }
        if ($errors) {
            $this->json(['errors' => $this->fieldPaths($errors)], 422);

            return;
        }
        $this->json(['scenario' => $scenario, 'valid' => true]);
    }

    private function fieldPaths(array $tree, string $prefix = ''): array
    {
        $result = [];
        foreach ($tree as $name => $rules) {
            $path = $prefix . $name;
            if (is_array(reset($rules))) {
                $result += $this->fieldPaths($rules, $path . '.');
            } else {
                $result[$path] = $rules;
            }
        }

        return $result;
    }

    private function json(array $result, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $result);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
