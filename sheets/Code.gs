var SHEET_SETTINGS = 'Настройки';
var SHEET_TX = 'Транзакции';
var SHEET_BUDGETS = 'Бюджеты';
var SHEET_REPORT = 'Отчёт';
var TOKEN_KEY = 'CASHAPP_TOKEN';

function onOpen() {
  SpreadsheetApp.getUi()
    .createMenu('Учёт трат')
    .addItem('Подготовить листы', 'prepareSheets')
    .addItem('Войти', 'login')
    .addSeparator()
    .addItem('Отправить транзакции', 'pushTransactions')
    .addItem('Отправить бюджеты', 'pushBudgets')
    .addItem('Загрузить транзакции', 'pullTransactions')
    .addItem('Загрузить бюджеты', 'pullBudgets')
    .addItem('Обновить отчёт', 'pullReport')
    .addToUi();
}

function prepareSheets() {
  var book = SpreadsheetApp.getActive();
  var settings = sheet_(book, SHEET_SETTINGS);
  if (settings.getLastRow() < 2) {
    settings.getRange(1, 1, 4, 2).setValues([
      ['ключ', 'значение'],
      ['API_URL', 'http://<публичный-адрес>:8080'],
      ['EMAIL', ''],
      ['PASSWORD', '']
    ]);
  }
  var tx = sheet_(book, SHEET_TX);
  if (String(tx.getRange(1, 1).getValue()) !== 'amount') {
    tx.getRange(1, 1, 1, 7).setValues([['amount', 'category', 'description', 'date', 'id', 'status', 'user_id']]);
  }
  var budgets = sheet_(book, SHEET_BUDGETS);
  if (String(budgets.getRange(1, 1).getValue()) !== 'category') {
    budgets.getRange(1, 1, 1, 5).setValues([['category', 'limit', 'period', 'status', 'user_id']]);
  }
  var report = sheet_(book, SHEET_REPORT);
  if (String(report.getRange(1, 1).getValue()) !== 'from') {
    report.getRange(1, 1, 4, 5).setValues([
      ['from', '2025-09-01', '', '', ''],
      ['to', '2025-09-30', '', '', ''],
      ['total', '', '', '', ''],
      ['user_id', 'category', 'total', 'limit', 'percent']
    ]);
  }
  SpreadsheetApp.getUi().alert('Листы готовы. Заполните API_URL, EMAIL и PASSWORD на листе «Настройки», затем выполните «Войти».');
}

function login() {
  var result = request_('/api/auth/login', 'post', {
    email: setting_('EMAIL'),
    password: setting_('PASSWORD')
  }, false);
  if (result.code !== 200 || !result.body.token) {
    PropertiesService.getUserProperties().deleteProperty(TOKEN_KEY);
    SpreadsheetApp.getUi().alert('Вход не выполнен: ' + errorText_(result));
    return;
  }
  PropertiesService.getUserProperties().setProperty(TOKEN_KEY, result.body.token);
  SpreadsheetApp.getUi().alert('Вход выполнен.');
}

function pushTransactions() {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_TX);
  if (!sheet) {
    prepareSheets();
    sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_TX);
  }
  var values = sheet.getDataRange().getValues();
  var sent = 0;
  for (var i = 1; i < values.length; i++) {
    if (values[i][4]) {
      continue;
    }
    if (values[i][0] === '' && values[i][1] === '') {
      continue;
    }
    var result = request_('/api/transactions', 'post', {
      amount: Number(values[i][0]),
      category: String(values[i][1]),
      description: String(values[i][2] || ''),
      date: formatDate_(values[i][3])
    }, true);
    var row = i + 1;
    if (result.code === 201) {
      sheet.getRange(row, 5).setValue(result.body.id);
      sheet.getRange(row, 6).setValue('ok');
      sent++;
    } else {
      sheet.getRange(row, 6).setValue(errorText_(result));
    }
  }
  SpreadsheetApp.getUi().alert('Отправлено транзакций: ' + sent);
}

function pushBudgets() {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_BUDGETS);
  if (!sheet) {
    prepareSheets();
    sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_BUDGETS);
  }
  var values = sheet.getDataRange().getValues();
  var sent = 0;
  for (var i = 1; i < values.length; i++) {
    if (values[i][0] === '' && values[i][1] === '') {
      continue;
    }
    var result = request_('/api/budgets', 'post', {
      category: String(values[i][0]),
      limit: Number(values[i][1])
    }, true);
    var row = i + 1;
    if (result.code === 201) {
      if (result.body.period) {
        sheet.getRange(row, 3).setValue(result.body.period);
      }
      sheet.getRange(row, 4).setValue('ok');
      sent++;
    } else {
      sheet.getRange(row, 4).setValue(errorText_(result));
    }
  }
  SpreadsheetApp.getUi().alert('Отправлено бюджетов: ' + sent);
}

function pullTransactions() {
  var result = request_('/api/transactions', 'get', null, true);
  if (result.code !== 200 || !Array.isArray(result.body)) {
    SpreadsheetApp.getUi().alert('Не удалось загрузить транзакции: ' + errorText_(result));
    return;
  }
  var sheet = sheet_(SpreadsheetApp.getActive(), SHEET_TX);
  clearBelowHeader_(sheet, 7);
  var rows = result.body.map(function (tx) {
    return [tx.amount, tx.category, tx.description || '', tx.date, tx.id, 'ok', tx.user_id || ''];
  });
  if (rows.length) {
    sheet.getRange(2, 1, rows.length, 7).setValues(rows);
  }
}

function pullBudgets() {
  var result = request_('/api/budgets', 'get', null, true);
  if (result.code !== 200 || !Array.isArray(result.body)) {
    SpreadsheetApp.getUi().alert('Не удалось загрузить бюджеты: ' + errorText_(result));
    return;
  }
  var sheet = sheet_(SpreadsheetApp.getActive(), SHEET_BUDGETS);
  clearBelowHeader_(sheet, 5);
  var rows = result.body.map(function (budget) {
    return [budget.category, budget.limit, budget.period || '', 'ok', budget.user_id || ''];
  });
  if (rows.length) {
    sheet.getRange(2, 1, rows.length, 5).setValues(rows);
  }
}

function pullReport() {
  var sheet = sheet_(SpreadsheetApp.getActive(), SHEET_REPORT);
  var from = formatDate_(sheet.getRange(1, 2).getValue());
  var to = formatDate_(sheet.getRange(2, 2).getValue());
  var result = request_('/api/reports/summary?from=' + encodeURIComponent(from) + '&to=' + encodeURIComponent(to), 'get', null, true);
  if (result.code !== 200 || !result.body || Array.isArray(result.body)) {
    SpreadsheetApp.getUi().alert('Не удалось обновить отчёт: ' + errorText_(result));
    return;
  }
  sheet.getRange(3, 1, 2, 5).setValues([
    ['total', result.body.total || 0, '', '', ''],
    ['user_id', 'category', 'total', 'limit', 'percent']
  ]);
  var last = sheet.getLastRow();
  if (last > 4) {
    sheet.getRange(5, 1, last - 4, 5).clearContent();
  }
  var categories = result.body.categories || [];
  var rows = categories.map(function (item) {
    return [
      item.user_id || '',
      item.category,
      item.total,
      item.limit == null ? '' : item.limit,
      item.percent == null ? '' : item.percent
    ];
  });
  if (rows.length) {
    sheet.getRange(5, 1, rows.length, 5).setValues(rows);
  }
}

function request_(path, method, payload, auth, retried) {
  var base = String(setting_('API_URL') || '').replace(/\/$/, '');
  if (!base) {
    return { code: 0, body: { error: 'API_URL пуст' } };
  }
  var headers = {};
  if (payload) {
    headers['Content-Type'] = 'application/json';
  }
  if (auth) {
    var token = PropertiesService.getUserProperties().getProperty(TOKEN_KEY);
    if (!token) {
      return { code: 401, body: { error: 'unauthorized' } };
    }
    headers.Authorization = 'Bearer ' + token;
  }
  var options = {
    method: method,
    headers: headers,
    muteHttpExceptions: true
  };
  if (payload) {
    options.payload = JSON.stringify(payload);
  }
  var response;
  try {
    response = UrlFetchApp.fetch(base + path, options);
  } catch (err) {
    return { code: 0, body: { error: String(err) } };
  }
  var code = response.getResponseCode();
  var text = response.getContentText() || '';
  var body = {};
  if (text) {
    try {
      body = JSON.parse(text);
    } catch (err) {
      body = { error: text };
    }
  }
  if (code === 401 && auth && !retried) {
    PropertiesService.getUserProperties().deleteProperty(TOKEN_KEY);
    var again = request_('/api/auth/login', 'post', {
      email: setting_('EMAIL'),
      password: setting_('PASSWORD')
    }, false, true);
    if (again.code === 200 && again.body.token) {
      PropertiesService.getUserProperties().setProperty(TOKEN_KEY, again.body.token);
      return request_(path, method, payload, auth, true);
    }
  }
  return { code: code, body: body };
}

function setting_(key) {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_SETTINGS);
  if (!sheet) {
    return '';
  }
  var values = sheet.getDataRange().getValues();
  for (var i = 1; i < values.length; i++) {
    if (String(values[i][0]).trim() === key) {
      return values[i][1];
    }
  }
  return '';
}

function sheet_(book, name) {
  return book.getSheetByName(name) || book.insertSheet(name);
}

function clearBelowHeader_(sheet, width) {
  var last = sheet.getLastRow();
  if (last > 1) {
    sheet.getRange(2, 1, last - 1, width).clearContent();
  }
}

function formatDate_(value) {
  if (Object.prototype.toString.call(value) === '[object Date]' && !isNaN(value.getTime())) {
    return Utilities.formatDate(value, Session.getScriptTimeZone(), 'yyyy-MM-dd');
  }
  return String(value || '').trim();
}

function errorText_(result) {
  if (result.body && result.body.error) {
    return String(result.body.error);
  }
  return 'HTTP ' + result.code;
}
