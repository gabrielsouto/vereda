<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Http\Exception\InternalErrorException;
use Cake\Http\Exception\NotFoundException;
use Cake\Utility\Hash;
use Cake\Utility\Inflector;
use Cake\Utility\Security;
use Cake\Utility\Text;
use Cake\Utility\Xml;
use Cake\View\JsonView;
use Normalizer;

final class UtilityCatalogController extends AppController
{
    public function initialize(): void
    {
        parent::initialize();
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(): void
    {
        $article = $this->fetchTable('Articles')->find()->where(['Articles.id' => 10])->first();
        if ($article === null) {
            throw new NotFoundException();
        }
        $entry = ['id' => (int)$article->id, 'title' => $article->title];
        $document = $this->readFixture([
            'catalog' => ['entries' => [$entry, ['id' => 99, 'title' => 'Revisão de café']]],
        ]);
        $path = 'catalog.entries.0.title';
        $accent = "Ac\u{0327}a\u{0303}o & Cafe\u{0301}";
        $nfc = Normalizer::normalize($accent, Normalizer::FORM_C);
        $updated = Hash::insert($document, $path, $nfc);
        $tree = Hash::nest([
            ['id' => 2, 'parent_id' => 1, 'value' => 'Crônicas'],
            ['id' => 1, 'parent_id' => null, 'value' => 'Redação'],
            ['id' => 3, 'parent_id' => 2, 'value' => 'Café'],
            ['id' => 4, 'parent_id' => null, 'value' => 'Arquivo'],
        ], ['idPath' => '{n}.id', 'parentPath' => '{n}.parent_id']);
        $json = Hash::get($document, 'catalog.entries.0');
        $xml = Xml::toArray(Xml::build(Xml::fromArray(['article' => $json])->saveXML()))['article'];
        $xml['id'] = (int)$xml['id'];
        $token = Security::randomBytes(32);
        $changed = $token;
        $changed[0] = chr(ord($changed[0]) ^ 1);
        $this->set('result', [
            'original' => Hash::get($document, $path),
            'updated' => Hash::extract($updated, 'catalog.entries.{n}.title'),
            'tree' => $this->projectTree($tree),
            'names' => [
                'plural' => Inflector::pluralize('blog_category'),
                'singular' => Inflector::singularize('people'),
                'invariant' => Inflector::pluralize('news'),
                'camel' => Inflector::camelize('ação_editorial'),
            ],
            'unicode' => ['nfc' => $nfc, 'slug' => Text::slug($accent)],
            'file' => 'catalog.json',
            'json' => $json,
            'xml' => $xml,
            'security' => [
                'bytes' => strlen($token),
                'equal' => hash_equals($token, $token),
                'changed' => hash_equals($token, $changed),
            ],
        ]);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }

    private function projectTree(array $rows): array
    {
        return array_map(fn (array $row): array => [
            'id' => $row['id'],
            'value' => $row['value'],
            'children' => $this->projectTree($row['children'] ?? []),
        ], $rows);
    }

    private function readFixture(array $document): array
    {
        $dir = sys_get_temp_dir() . DIRECTORY_SEPARATOR . 'vereda-catalog-' . bin2hex(Security::randomBytes(16));
        if (!mkdir($dir, 0700)) {
            throw new InternalErrorException();
        }
        $file = $dir . DIRECTORY_SEPARATOR . 'catalog.json';
        try {
            if (file_put_contents($file, json_encode($document, JSON_THROW_ON_ERROR)) === false) {
                throw new InternalErrorException();
            }
            $contents = file_get_contents($file);
            if ($contents === false) {
                throw new InternalErrorException();
            }

            return json_decode($contents, true, 512, JSON_THROW_ON_ERROR);
        } finally {
            if (is_file($file)) {
                unlink($file);
            }
            rmdir($dir);
        }
    }
}
