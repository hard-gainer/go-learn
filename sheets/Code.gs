const SHEETS = {
  transactions: 'Транзакции',
  budgets: 'Бюджеты',
  report: 'Отчёт',
};
const API_URL = 'LEDGER_API_URL';
const ACCESS_TOKEN = 'LEDGER_ACCESS_TOKEN';

function onOpen() {
  SpreadsheetApp.getUi().createMenu('Личные траты')
    .addItem('Настроить таблицу', 'setupSheets')
    .addItem('Войти или зарегистрироваться', 'showSignIn')
    .addItem('Включить отправку по флажку', 'enableAutoSync')
    .addItem('Отправить выбранные строки', 'sendSelection')
    .addItem('Обновить отчёт', 'refreshReport')
    .addItem('Выйти', 'signOut')
    .addToUi();
}

function setupSheets() {
  const book = SpreadsheetApp.getActive();
  const tx = getOrCreateSheet_(book, SHEETS.transactions);
  const budgets = getOrCreateSheet_(book, SHEETS.budgets);
  const report = getOrCreateSheet_(book, SHEETS.report);
  header_(tx, 1, ['Дата', 'Сумма', 'Категория', 'Описание', 'Отправить', 'Результат', 'ID запроса']);
  header_(budgets, 1, ['Категория', 'Лимит', 'Отправить', 'Результат']);
  header_(report, 1, ['Начало периода', 'Конец периода']);
  header_(report, 4, ['Категория', 'Расходы', 'Бюджет', 'Использовано']);
  const timezone = book.getSpreadsheetTimeZone();
  const today = Utilities.formatDate(new Date(), timezone, 'yyyy-MM-dd');
  report.getRange('A2:B2').setNumberFormat('@');
  if (report.getRange('A2').isBlank()) report.getRange('A2').setValue(today.slice(0, 8) + '01');
  if (report.getRange('B2').isBlank()) report.getRange('B2').setValue(today);
  tx.getRange('A2:A').setNumberFormat('yyyy-mm-dd');
  tx.getRange('B2:B').setNumberFormat('0.00');
  tx.getRange('C2:D').setNumberFormat('@');
  budgets.getRange('A2:A').setNumberFormat('@');
  budgets.getRange('B2:B').setNumberFormat('0.00');
  report.getRange('B5:C').setNumberFormat('0.00');
  report.getRange('D5:D').setNumberFormat('0.00%');
  const checkbox = SpreadsheetApp.newDataValidation().requireCheckbox().setAllowInvalid(false).build();
  tx.getRange('E2:E').setDataValidation(checkbox);
  budgets.getRange('C2:C').setDataValidation(checkbox);
  tx.hideColumns(7);
  tx.setColumnWidth(6, 330);
  budgets.setColumnWidth(4, 330);
  [tx, budgets, report].forEach(sheet => sheet.setFrozenRows(sheet === report ? 4 : 1));
}

function getOrCreateSheet_(book, name) {
  return book.getSheetByName(name) || book.insertSheet(name);
}

function header_(sheet, row, values) {
  sheet.getRange(row, 1, 1, values.length)
    .setValues([values]).setBackground('#214f42').setFontColor('#ffffff').setFontWeight('bold');
}

function showSignIn() {
  SpreadsheetApp.getUi().showModalDialog(
    HtmlService.createHtmlOutputFromFile('Auth').setWidth(420).setHeight(320),
    'Вход в систему личных трат'
  );
}

function savedApiUrl() {
  return PropertiesService.getUserProperties().getProperty(API_URL) || '';
}

function authenticate(form) {
  const base = String(form.url || '').trim().replace(/\/+$/, '');
  if (!/^https:\/\/[a-z0-9.-]+(?::[0-9]+)?$/i.test(base)) {
    throw new Error('Введите публичный HTTPS-адрес Gateway без пути.');
  }
  const route = form.register ? '/auth/register' : '/auth/login';
  const data = request_(base, 'post', route, {email: form.email, password: form.password}, '');
  if (!data.access_token) throw new Error('Gateway не вернул токен.');
  PropertiesService.getUserProperties().setProperties({
    [API_URL]: base,
    [ACCESS_TOKEN]: data.access_token,
  });
}

function signOut() {
  PropertiesService.getUserProperties().deleteProperty(ACCESS_TOKEN);
  SpreadsheetApp.getActive().toast('Вы вышли из системы.');
}

function enableAutoSync() {
  const book = SpreadsheetApp.getActive();
  const exists = ScriptApp.getUserTriggers(book).some(trigger => trigger.getHandlerFunction() === 'handleSheetEdit');
  if (!exists) ScriptApp.newTrigger('handleSheetEdit').forSpreadsheet(book).onEdit().create();
  book.toast('Отмечайте флажок «Отправить» в заполненной строке.');
}

function handleSheetEdit(event) {
  const range = event.range;
  const settings = rowSettings_(range.getSheet());
  if (!settings || range.getColumn() > settings.checkbox || range.getLastColumn() < settings.checkbox) return;
  sendRows_(range, settings, true);
}

function sendSelection() {
  const range = SpreadsheetApp.getActiveRange();
  const settings = range && rowSettings_(range.getSheet());
  if (!settings) {
    SpreadsheetApp.getUi().alert('Выберите строки на листе «Транзакции» или «Бюджеты».');
    return;
  }
  sendRows_(range, settings, false);
}

function rowSettings_(sheet) {
  switch (sheet.getName()) {
    case SHEETS.transactions: return {isTransaction: true, checkbox: 5, status: 6, requestId: 7};
    case SHEETS.budgets: return {isTransaction: false, checkbox: 3, status: 4};
    default: return null;
  }
}

function sendRows_(range, settings, checkedOnly) {
  const book = SpreadsheetApp.getActive();
  const first = Math.max(2, range.getRow());
  if (range.getLastRow() - first + 1 > 50) {
    book.toast('Отправляйте до 50 строк за один раз.');
    return;
  }
  const lock = LockService.getDocumentLock();
  if (!lock.tryLock(10000)) {
    book.toast('Предыдущая отправка ещё выполняется. Повторите операцию.');
    return;
  }
  try {
    const sheet = range.getSheet();
    const timezone = book.getSpreadsheetTimeZone();
    for (let row = first; row <= range.getLastRow(); row++) {
      const values = sheet.getRange(row, 1, 1, settings.requestId || settings.status).getValues()[0];
      if (checkedOnly && values[settings.checkbox - 1] !== true) continue;
      const status = sheet.getRange(row, settings.status);
      try {
        if (settings.isTransaction) {
          if (String(values[settings.status - 1]).startsWith('Записано · ')) continue;
          const date = dateString_(values[0], timezone);
          const amount = positiveNumber_(values[1]);
          const category = requiredText_(values[2]);
          const description = requiredText_(values[3]);
          const requestId = values[settings.requestId - 1] || Utilities.getUuid();
          sheet.getRange(row, settings.requestId).setValue(requestId);
          SpreadsheetApp.flush();
          const result = api_('post', '/api/transactions', {date, amount, category, description, request_id: requestId});
          status.setValue('Записано · ' + result.id);
        } else {
          const category = requiredText_(values[0]);
          const limit = positiveNumber_(values[1]);
          api_('post', '/api/budgets', {category, limit});
          status.setValue('Лимит сохранён');
        }
      } catch (error) {
        status.setValue('Ошибка · ' + error.message);
      } finally {
        sheet.getRange(row, settings.checkbox).setValue(false);
      }
    }
  } finally {
    SpreadsheetApp.flush();
    lock.releaseLock();
  }
}

function refreshReport() {
  const book = SpreadsheetApp.getActive();
  const sheet = book.getSheetByName(SHEETS.report);
  try {
    if (!sheet) throw new Error('Сначала настройте таблицу.');
    const dates = sheet.getRange('A2:B2').getValues()[0];
    const tz = book.getSpreadsheetTimeZone();
    const from = dateString_(dates[0], tz);
    const to = dateString_(dates[1], tz);
    const report = api_('get', '/api/reports/summary?from=' + from + '&to=' + to);
    const rows = report.categories.map(row => [
      safeCellText_(row.category), row.spent, row.budget === null ? '' : row.budget,
      row.budget_used_percent === null ? '' : row.budget_used_percent / 100,
    ]);
    rows.push(['Всего расходов', report.total_expenses, '', '']);
    const needed = 4 + rows.length - sheet.getMaxRows();
    if (needed > 0) sheet.insertRowsAfter(sheet.getMaxRows(), needed);
    if (sheet.getLastRow() >= 5) sheet.getRange(5, 1, sheet.getLastRow() - 4, 4).clearContent().setFontWeight('normal');
    sheet.getRange(5, 1, rows.length, 4).setValues(rows);
    sheet.getRange(5, 2, rows.length, 2).setNumberFormat('0.00');
    sheet.getRange(5, 4, rows.length, 1).setNumberFormat('0.00%');
    sheet.getRange(4 + rows.length, 1, 1, 4).setFontWeight('bold');
    book.setActiveSheet(sheet);
  } catch (error) {
    SpreadsheetApp.getUi().alert(error.message);
  }
}

function dateString_(value, timezone) {
  if (value instanceof Date && !isNaN(value.getTime())) return Utilities.formatDate(value, timezone, 'yyyy-MM-dd');
  if (/^\d{4}-\d{2}-\d{2}$/.test(String(value))) return String(value);
  throw new Error('Укажите дату в формате ГГГГ-ММ-ДД.');
}

function requiredText_(value) {
  const text = String(value).trim();
  if (!text) throw new Error('Заполните текстовые поля строки.');
  return text;
}

function positiveNumber_(value) {
  if (typeof value !== 'number' || !Number.isFinite(value) || value <= 0) {
    throw new Error('Введите положительное число в поле суммы или лимита.');
  }
  return value;
}

function safeCellText_(value) {
  return /^[=+\-@]/.test(value) ? "'" + value : value;
}

function api_(method, path, body) {
  const props = PropertiesService.getUserProperties();
  const token = props.getProperty(ACCESS_TOKEN);
  const url = props.getProperty(API_URL);
  if (!token || !url) throw new Error('Войдите через меню «Личные траты».');
  return request_(url, method, path, body, token);
}

function request_(base, method, path, body, token) {
  const options = {method, muteHttpExceptions: true, followRedirects: false, headers: {}};
  if (token) options.headers.Authorization = 'Bearer ' + token;
  if (body !== undefined) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(body);
  }

  const response = UrlFetchApp.fetch(base + path, options);
  const status = response.getResponseCode();
  let data = {};
  try {
    data = JSON.parse(response.getContentText());
  } catch {
    throw new Error('Gateway вернул неожиданный ответ (HTTP ' + status + ').');
  }
  if (status === 401 && token) throw new Error('Войдите снова и повторите операцию.');
  if (status < 200 || status >= 300) throw new Error(data.error || 'HTTP ' + status);
  return data;
}
