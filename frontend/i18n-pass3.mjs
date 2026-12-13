import { readFileSync, writeFileSync, readdirSync, statSync } from 'fs'
import { join, extname } from 'path'

const base = 'O:\\projects\\Workspace_Go\\PowerDNSGoAdmin\\frontend\\src'

function getAllVueFiles(dir) {
  const results = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) results.push(...getAllVueFiles(full))
    else if (extname(full) === '.vue') results.push(full)
  }
  return results
}

const skip = new Set(['App.vue','ThemeToggle.vue','Toast.vue','LoadingSkeleton.vue','FieldError.vue','Pagination.vue','Modal.vue','SearchInput.vue'])
const files = getAllVueFiles(base).filter(f => !skip.has(f.split(/[\\/]/).pop()))

// Exact replacements: the FULL match string -> replacement
// Keys are sorted by length descending to avoid partial matches
const replacements = [
  // Template text: >Text</tag>
  ['>Записи<', '> {{ t(\'zones.records') }} <'],
  ['>Записей<', '> {{ t(\'zones.records') }} <'],
  ['>Действия<', '> {{ t(\'common.actions') }} <'],
  ['>Загрузка...<', '> {{ t(\'common.loading') }} <'],
  ['>Загрузка<', '> {{ t(\'common.loading') }} <'],
  ['>Нет данных<', '> {{ t(\'common.noData') }} <'],
  ['>Зоны не найдены<', '> {{ t(\'zones.noZones') }} <'],
  ['>Записи не найдены<', '> {{ t(\'records.noRecords') }} <'],
  ['>Нет пользователей<', '> {{ t(\'users.noUsers') }} <'],
  ['>Группы не найдены<', '> {{ t(\'groups.noGroups') }} <'],
  ['>Шаблоны не найдены<', '> {{ t(\'templates.noTemplates') }} <'],
  ['>Supermasters не найдены<', '> {{ t(\'supermasters.noSupermasters') }} <'],
  ['>TSIG-ключи не найдены<', '> {{ t(\'tsig.noKeys') }} <'],
  ['>Токены не найдены<', '> {{ t(\'tokens.noTokens') }} <'],
  ['>Нет активных сессий<', '> {{ t(\'sessions.noSessions') }} <'],
  ['>Ключи не найдены<', '> {{ t(\'dnssec.keysNotFound') }} <'],
  ['>Комментариев нет<', '> {{ t(\'comments.noComments') }} <'],
  ['>Записи не найдены<', '> {{ t(\'records.noRecords') }} <'],
  ['>Метаданные не заданы<', '> {{ t(\'metadata.notSet') }} <'],
  ['>DS / CDS записи отсутствуют<', '> {{ t(\'dnssec.dsRecordsMissing') }} <'],
  ['>Метаданные не заданы<', '> {{ t(\'metadata.notSet') }} <'],
  ['>Права не заданы<', '> {{ t(\'permissions.notSet') }} <'],
  ['>Ничего не найдено<', '> {{ t(\'search.nothing') }} <'],
  ['>Результаты обрезаны<', '> {{ t(\'search.truncated') }} <'],
  ['>Нет записей<', '> {{ t(\'records.noRecords') }} <'],
  ['>Нет пользователей<', '> {{ t(\'users.noUsers') }} <'],
  ['>Удалить<', '> {{ t(\'common.delete') }} <'],
  ['>Изм.<', '> {{ t(\'common.edit') }} <'],
  ['>Создать<', '> {{ t(\'common.create') }} <'],
  ['>Добавить<', '> {{ t(\'common.add') }} <'],
  ['>Отмена<', '> {{ t(\'common.cancel') }} <'],
  ['>Закрыть<', '> {{ t(\'common.close') }} <'],
  ['>Сохранить<', '> {{ t(\'common.save') }} <'],
  ['>Все<', '> {{ t(\'records.all') }} <'],
  ['>Прочие<', '> {{ t(\'records.other') }} <'],
  ['>Вкл/Откл<', '> {{ t(\'records.enableDisable') }} <'],
  ['>Снять выделение<', '> {{ t(\'records.clearSelection') }} <'],
  ['>Только чтение<', '> {{ t(\'records.readOnly') }} <'],
  ['>Отключена<', '> {{ t(\'records.disabled') }} <'],
  ['>Комм.<', '> {{ t(\'records.comments') }} <'],
  ['>Настройки<', '> {{ t(\'zones.settings') }} <'],
  ['>Настройки зоны<', '> {{ t(\'zones.zoneSettings') }} <'],
  ['>DS / CDS записи<', '> {{ t(\'dnssec.dsRecords') }} <'],
  ['>Текст<', '> {{ t(\'bulk.textTab') }} <'],
  ['>План:<', '> {{ t(\'bulk.plan') }} <'],
  ['>Результат<', '> {{ t(\'bulk.result') }} <'],
  ['>Комментарии<', '> {{ t(\'comments.title') }} <'],
  ['>Проверить<', '> {{ t(\'bulk.check') }} <'],
  ['>Применить<', '> {{ t(\'bulk.apply') }} <'],
  ['>Статистика<', '> {{ t(\'monitor.stats') }} <'],
  ['>Конфигурация<', '> {{ t(\'monitor.config') }} <'],
  ['>Аптайм<', '> {{ t(\'monitor.uptime') }} <'],
  ['>Латентность<', '> {{ t(\'monitor.latency') }} <'],
  ['>Очередь<', '> {{ t(\'monitor.queue') }} <'],
  ['>UDP-запросы<', '> {{ t(\'monitor.udpQueries') }} <'],
  ['>TCP-запросы<', '> {{ t(\'monitor.tcpQueries') }} <'],
  ['>Все зоны (*)<', '> {{ t(\'permissions.allZones') }} <'],
  ['>Все зоны<', '> {{ t(\'permissions.allZones') }} <'],
]

for (const file of files) {
  let content = readFileSync(file, 'utf-8')
  if (!/[\u0400-\u04FF]/.test(content)) continue
  let orig = content

  // Simple string replacement for each pattern
  for (const [from, to] of replacements) {
    while (content.includes(from)) {
      content = content.replace(from, to)
    }
  }

  // Now handle || 'Russian' fallback messages in script
  const fallbackReplacements = [
    ['|| \'Ошибка загрузки зон\'', '|| t(\'zones.loadError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'records.deleteError\')'],
    ['|| \'Ошибка сохранения\'', '|| t(\'records.saveError\')'],
    ['|| \'Ошибка авторизации\'', '|| t(\'login.authError\')'],
    ['|| \'Неверный код\'', '|| t(\'login.invalidCode\')'],
    ['|| \'Ошибка загрузки статистики\'', '|| t(\'monitor.statsLoadError\')'],
    ['|| \'Ошибка загрузки конфигурации\'', '|| t(\'monitor.configLoadError\')'],
    ['|| \'Ошибка очистки кэша\'', '|| t(\'monitor.flushError\')'],
    ['|| \'Ошибка отправки\'', '|| t(\'monitor.testEmailError\')'],
    ['|| \'Ошибка загрузки журнала\'', '|| t(\'audit.loadError\')'],
    ['|| \'Ошибка загрузки пользователей\'', '|| t(\'users.loadError\')'],
    ['|| \'Ошибка создания\'', '|| t(\'users.createError\')'],
    ['|| \'Ошибка обновления\'', '|| t(\'users.updateError\')'],
    ['|| \'Ошибка сброса\'', '|| t(\'users.resetError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'users.deleteError\')'],
    ['|| \'Ошибка загрузки прав\'', '|| t(\'users.loadPermsError\')'],
    ['|| \'Ошибка сохранения прав\'', '|| t(\'users.savePermsError\')'],
    ['|| \'Ошибка загрузки групп\'', '|| t(\'groups.loadError\')'],
    ['|| \'Ошибка сохранения\'', '|| t(\'groups.saveError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'groups.deleteError\')'],
    ['|| \'Ошибка обновления участников\'', '|| t(\'groups.membersUpdateError\')'],
    ['|| \'Ошибка обновления прав\'', '|| t(\'groups.permsUpdateError\')'],
    ['|| \'Ошибка загрузки шаблонов\'', '|| t(\'templates.loadError\')'],
    ['|| \'Ошибка предпросмотра\'', '|| t(\'templates.previewError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'templates.deleteError\')'],
    ['|| \'Ошибка загрузки ключей\'', '|| t(\'tsig.loadError\')'],
    ['|| \'Ошибка сохранения ключа\'', '|| t(\'tsig.saveError\')'],
    ['|| \'Ошибка удаления ключа\'', '|| t(\'tsig.deleteError\')'],
    ['|| \'Ошибка создания ключа\'', '|| t(\'tsig.createError\')'],
    ['|| \'Ошибка загрузки supermasters\'', '|| t(\'supermasters.loadError\')'],
    ['|| \'Ошибка создания\'', '|| t(\'supermasters.createError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'supermasters.deleteError\')'],
    ['|| \'Ошибка создания токена\'', '|| t(\'tokens.createError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'tokens.deleteError\')'],
    ['|| \'Ошибка загрузки токенов\'', '|| t(\'tokens.createError\')'],
    ['|| \'Ошибка создания токена\'', '|| t(\'dyndns.createError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'dyndns.deleteError\')'],
    ['|| \'Ошибка загрузки токенов\'', '|| t(\'dyndns.createError\')'],
    ['|| \'Ошибка загрузки метаданных\'', '|| t(\'metadata.loadError\')'],
    ['|| \'Ошибка сохранения\'', '|| t(\'metadata.saveError\')'],
    ['|| \'Ошибка удаления\'', '|| t(\'metadata.deleteError\')'],
    ['|| \'Ошибка загрузки DNSSEC\'', '|| t(\'dnssec.loadError\')'],
    ['|| \'Ошибка создания ключа\'', '|| t(\'dnssec.createError\')'],
    ['|| \'Ошибка удаления ключа\'', '|| t(\'dnssec.deleteError\')'],
    ['|| \'Ошибка обновления ключа\'', '|| t(\'dnssec.updateError\')'],
    ['|| \'Ошибка rectify\'', '|| t(\'zone.rectifyError\')'],
    ['|| \'Ошибка notify\'', '|| t(\'zone.notifyError\')'],
    ['|| \'Ошибка retrieve\'', '|| t(\'zone.retrieveError\')'],
    ['|| \'Ошибка экспорта\'', '|| t(\'zone.exportError\')'],
    ['|| \'Ошибка применения шаблона\'', '|| t(\'zone.templateApplyError\')'],
    ['|| \'Ошибка создания зоны\'', '|| t(\'zones.createError\')'],
    ['|| \'Ошибка загрузки сессий\'', '|| t(\'sessions.loadError\')'],
    ['|| \'Ошибка отзыва\'', '|| t(\'sessions.revokeError\')'],
    ['|| \'Ошибка завершения сессии\'', '|| t(\'sessions.sessionEndError\')'],
    ['|| \'Ошибка настройки\'', '|| t(\'totp.setupError\')'],
    ['|| \'Ошибка отключения\'', '|| t(\'totp.disableError\')'],
    ['|| \'Не удалось определить обратную зону\'', '|| t(\'zones.reverseResolveError\')'],
    ['|| \'Ошибка создания обратной зоны\'', '|| t(\'zones.reverseCreateError\')'],
    ['|| \'Ошибка массового создания\'', '|| t(\'zones.bulkError\')'],
    ['|| \'Ошибка отката\'', '|| t(\'audit.rollbackError\')'],
    ['|| \'Ошибка сохранения шаблона\'', '|| t(\'templates.saveError\')'],
    ['|| \'Ошибка смены пароля\'', '|| t(\'profile.passwordChangeError\')'],
    ['|| \'Ошибка проверки\'', '|| t(\'bulk.checkError\')'],
    ['|| \'Ошибка применения\'', '|| t(\'bulk.applyError\')'],
    ['|| \'Не удалось определить имя для данного IP\'', '|| t(\'records.failedResolve\')'],
    ['|| \'Ошибка запроса reverse\'', '|| t(\'records.reverseQueryError\')'],
    ['|| \'Ошибка загрузки сессий\'', '|| t(\'sessions.loadError\')'],
  ]

  // Sort by length descending to avoid partial matches
  const sortedFallbacks = fallbackReplacements.sort((a,b) => b[0].length - a[0].length)
  const processed = new Set()
  for (const [from, to] of sortedFallbacks) {
    if (processed.has(from)) continue
    while (content.includes(from)) {
      content = content.replace(from, to)
    }
    processed.add(from)
  }

  // Handle JS string literals: 'Russian' in script section -> t('key')
  // These are strings like: text: 'Запись обновлена' -> text: t('records.updated')
  const jsReplacements = [
    ["'Запись обновлена'", "t('records.updated')"],
    ["'Запись добавлена'", "t('records.added')"],
    ["'Запись удалена'", "t('records.deleted')"],
    ["'Настройки зоны обновлены'", "t('zones.settingsSaved')"],
    ["'Notify отправлен'", "t('zone.notifySent')"],
    ["'AXFR retrieve выполнен'", "t('zone.retrieveDone')"],
    ["'Rectify выполнен'", "t('zone.rectifyDone')"],
    ["'Кэш очищен'", "t('monitor.cacheFlushed')"],
    ["'Изменение откачено'", "t('audit.rolledBack')"],
    ["'Пользователь создан'", "t('users.created')"],
    ["'Пользователь удалён'", "t('users.deleted')"],
    ["'Пароль сброшен'", "t('users.passwordReset')"],
    ["'E-mail обновлён'", "t('users.emailSaved')"],
    ["'Права обновлены'", "t('users.savePerms')"],
    ["'Роль обновлена'", "t('users.roleUpdated')"],
    ["'Пользователь активирован'", "t('users.activated')"],
    ["'Пользователь деактивирован'", "t('users.deactivated')"],
    ["'Группа создана'", "t('groups.created')"],
    ["'Группа обновлена'", "t('groups.updated')"],
    ["'Группа удалена'", "t('groups.deleted')"],
    ["'Участники обновлены'", "t('groups.membersUpdated')"],
    ["'Права обновлены'", "t('groups.permsUpdated')"],
    ["'Шаблон обновлён'", "t('templates.updated')"],
    ["'Шаблон создан'", "t('templates.created')"],
    ["'Шаблон удалён'", "t('templates.deleted')"],
    ["'Ключ создан'", "t('tsig.created')"],
    ["'Ключ обновлён'", "t('tsig.updated')"],
    ["'Ключ удалён'", "t('tsig.deleted')"],
    ["'Ключ скопирован в буфер обмена'", "t('tsig.copied')"],
    ["'Supermaster добавлен'", "t('supermasters.added')"],
    ["'Supermaster удалён'", "t('supermasters.deleted')"],
    ["'Токен создан'", "t('tokens.created')"],
    ["'Токен удалён'", "t('tokens.deleted')"],
    ["'Токен скопирован'", "t('tokens.copied')"],
    ["'Зона создана'", "t('zones.created')"],
    ["'Зона удалена'", "t('zones.deleted')"],
    ["'Зона импортирована. Записей: '", "t('zones.imported')"],
    ["'Обратная зона создана'", "t('zones.reverseCreated')"],
    ["'Обработано: '", "t('zones.bulkResult')"],
    ["'Метаданные сохранены'", "t('metadata.saved')"],
    ["'Метаданные обновлены'", "t('metadata.updated')"],
    ["'Метаданные удалены'", "t('metadata.deleted')"],
    ["'Ключ создан'", "t('dnssec.created')"],
    ["'Ключ удалён'", "t('dnssec.deleted')"],
    ["'Зона обработана (rectify)'", "t('dnssec.rectifyDone')"],
    ["'Комментарии сохранены'", "t('comments.saved')"],
    ["'Сессия завершена'", "t('sessions.sessionEnded')"],
    ["'Пароль изменён'", "t('profile.passwordChanged')"],
    ["'E-mail сохранён'", "t('profile.emailSaved')"],
    ["'2FA включена'", "t('totp.enabled')"],
    ["'2FA отключена'", "t('totp.disabled')"],
    ["'Токен скопирован'", "t('dyndns.copied')"],
    ["'Токен создан'", "t('dyndns.created')"],
    ["'Токен удалён'", "t('dyndns.deleted')"],
    ["'Скопировано'", "t('common.copied')"],
    ["'Скопировано в буфер обмена'", "t('common.copyToClipboard')"],
  ]

  for (const [from, to] of jsReplacements) {
    while (content.includes(from)) {
      content = content.replace(from, to)
    }
  }

  if (content !== orig) {
    writeFileSync(file, content, 'utf-8')
    const short = file.replace(base, 'src')
    console.log(`Updated: ${short}`)
  }
}

console.log('\nDone!')
