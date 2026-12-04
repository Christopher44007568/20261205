// UI message catalog. Dates themselves are formatted with Intl APIs; these
// strings cover every piece of chrome around the picker.

export const SUPPORTED_LOCALES = ['en-US', 'zh-CN', 'ja-JP'];

const MESSAGES = {
  'en-US': {
    appTitle: 'Localized Date Range',
    startLabel: 'Start date',
    endLabel: 'End date',
    timezoneLabel: 'Timezone',
    localeLabel: 'Display language',
    submit: 'Apply range',
    saveDraft: 'Save draft',
    history: 'History',
    closeHistory: 'Close',
    boundaryLabel: 'Absolute filter window (UTC)',
    localLabel: 'Local dates',
    invalidEnd: 'End date is earlier than the start date',
    invalidDate: 'Enter a date as yyyy-MM-dd',
    missingField: 'Both dates are required',
    queryBlocked: 'Query blocked until the range is valid',
    emptyHistory: 'No queries yet',
    importLegacy: 'Replay legacy operation',
    importDenied: 'Restore refused: the legacy record belongs to another user',
    importRestored: 'Unfinished selection restored',
    keyboardHint: 'Arrow keys move focus · Enter selects · PageUp/PageDown change month',
    calendarView: 'Calendar',
    formView: 'Form',
    draftSaved: 'Draft saved',
    serverError: 'Server rejected the request',
  },
  'zh-CN': {
    appTitle: '本地化日期区间',
    startLabel: '开始日期',
    endLabel: '结束日期',
    timezoneLabel: '时区',
    localeLabel: '显示语言',
    submit: '应用区间',
    saveDraft: '保存草稿',
    history: '历史记录',
    closeHistory: '关闭',
    boundaryLabel: '绝对筛选窗口（UTC）',
    localLabel: '本地日期',
    invalidEnd: '结束日期早于开始日期',
    invalidDate: '请按 yyyy-MM-dd 输入日期',
    missingField: '开始和结束日期都不能为空',
    queryBlocked: '区间无效，已阻止查询',
    emptyHistory: '暂无查询记录',
    importLegacy: '重放旧操作',
    importDenied: '已拒绝恢复：旧数据归属其他用户',
    importRestored: '已恢复未完成的选择',
    keyboardHint: '方向键移动焦点 · 回车选择 · PageUp/PageDown 切换月份',
    calendarView: '日历',
    formView: '表单',
    draftSaved: '草稿已保存',
    serverError: '服务器拒绝了请求',
  },
  'ja-JP': {
    appTitle: 'ローカライズ日付範囲',
    startLabel: '開始日',
    endLabel: '終了日',
    timezoneLabel: 'タイムゾーン',
    localeLabel: '表示言語',
    submit: '範囲を適用',
    saveDraft: '下書き保存',
    history: '履歴',
    closeHistory: '閉じる',
    boundaryLabel: '絶対フィルター区間（UTC）',
    localLabel: 'ローカル日付',
    invalidEnd: '終了日が開始日より前です',
    invalidDate: 'yyyy-MM-dd の形式で入力してください',
    missingField: '開始日と終了日は両方必要です',
    queryBlocked: '範囲が無効なためクエリを中止しました',
    emptyHistory: 'クエリ履歴はありません',
    importLegacy: '旧操作を再生',
    importDenied: '復元拒否：旧レコードは別のユーザーに属しています',
    importRestored: '未完了の選択を復元しました',
    keyboardHint: '矢印キーで移動 · Enter で選択 · PageUp/PageDown で月切替',
    calendarView: 'カレンダー',
    formView: 'フォーム',
    draftSaved: '下書きを保存しました',
    serverError: 'サーバーが要求を拒否しました',
  },
};

export function t(locale, key) {
  const catalog = MESSAGES[locale] || MESSAGES['en-US'];
  return catalog[key] ?? MESSAGES['en-US'][key] ?? key;
}

// Maps backend field codes onto localized explanation strings.
export function explainValidation(locale, fields) {
  if (!Array.isArray(fields) || fields.length === 0) {
    return t(locale, 'serverError');
  }
  const codeToKey = {
    END_BEFORE_START: 'invalidEnd',
    INVALID_DATE: 'invalidDate',
    MISSING_FIELD: 'missingField',
  };
  return fields
    .map((f) => t(locale, codeToKey[f.code] || 'serverError'))
    .join('；');
}
