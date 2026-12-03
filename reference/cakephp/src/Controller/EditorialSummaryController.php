<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Response;
use Cake\I18n\DateTime;
use Cake\I18n\I18n;
use Cake\I18n\Number;
use Cake\I18n\Package;
use Cake\I18n\Translator;
use DateTimeZone;

final class EditorialSummaryController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(): Response
    {
        $portuguese = $this->request->getQuery('locale') === 'pt-BR';
        $locale = $portuguese ? 'pt_BR' : 'en_US';
        $filter = $this->request->getQuery('article', '');
        $query = $this->fetchTable('Articles')->find();
        if ($filter !== '') {
            if (!is_string($filter) || !preg_match('/\A[1-9][0-9]{0,17}\z/', $filter)) {
                return $this->json(['error' => 'ID de artigo inválido'], 422);
            }
            $query->where(['Articles.id' => (int)$filter]);
        }
        $count = $query->count();
        $previous = I18n::getLocale();
        I18n::setLocale($locale);
        try {
            I18n::setTranslator('editorial', static function () use ($portuguese): Package {
                $articleKey = Translator::PLURAL_PREFIX . '%d articles';
                $fallback = [
                    'title' => 'Editorial summary', $articleKey => ['%d article', '%d articles'],
                    'calendar' => 'Editorial calendar',
                ];
                $messages = $portuguese
                    ? ['title' => 'Resumo editorial', $articleKey => ['%d artigo', '%d artigos']] + $fallback
                    : $fallback;

                return new Package('sprintf', null, $messages);
            });
            $zone = new DateTimeZone($portuguese ? 'America/Sao_Paulo' : 'America/New_York');
            $clock = static fn(): DateTime => new DateTime('2025-03-01T02:30:00Z');
            $now = $clock()->setTimezone($zone);
            $weekday = (int)$now->format('w');
            $offset = ($weekday - ($portuguese ? 1 : 0) + 7) % 7;
            $month = $now->modify('first day of this month');
            $review = $this->review($month);
            if ($review <= $now) {
                $review = $this->review($month->modify('+1 month'));
            }
            $budget = Number::currency(1234.56, 'BRL', ['pattern' => '¤ #,##0.00']);

            return $this->json([
                'locale' => str_replace('_', '-', $locale),
                'title' => __d('editorial', 'title'),
                'articles' => __dn('editorial', '%d article', '%d articles', $count, $count),
                'calendar' => __d('editorial', 'calendar'),
                'estimated_views' => Number::format(12345),
                'number' => Number::format(1234.56, ['places' => 2]),
                'budget' => preg_replace('/\h+/u', ' ', $budget),
                'date' => $now->i18nFormat($portuguese ? 'dd/MM/yyyy HH:mm' : 'MM/dd/yyyy HH:mm'),
                'week_start' => $now->modify("-{$offset} days")->format('Y-m-d'),
                'next_review' => $review->format(DATE_ATOM),
            ]);
        } finally {
            I18n::setLocale($previous);
        }
    }

    private function review(DateTime $month): DateTime
    {
        return $month->modify('last day of this month')->setTime(9, 0);
    }

    private function json(array $body, int $status = 200): Response
    {
        return $this->getResponse()->withStatus($status)->withType('application/json')
            ->withStringBody(json_encode($body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }
}
