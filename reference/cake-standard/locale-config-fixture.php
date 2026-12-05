<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Core\Configure;
use Cake\I18n\I18n;
use Cake\I18n\Number;

Configure::write('App.paths.locales', [rtrim($argv[1], '/\\') . DIRECTORY_SEPARATOR]);
$zone = date_default_timezone_get();
$time = new DateTimeImmutable('2025-07-14T18:17:00+00:00');
echo json_encode([
    'locale' => str_replace('_', '-', I18n::getLocale()),
    'timezone' => $zone,
    'welcome' => __('Welcome'),
    'missing' => __('Other'),
    'number' => Number::format(1234.5, ['places' => 2]),
    'date' => $time->setTimezone(new DateTimeZone($zone))->format('Y-m-d H:i P'),
], JSON_THROW_ON_ERROR);
