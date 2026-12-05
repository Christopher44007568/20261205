// Message catalog shared with the Go simulator's message IDs.

export const MESSAGE_IDS = Object.freeze({
  SAVE_SUCCEEDED: 'save.succeeded',
  SAVE_FAILED: 'save.failed',
  FILTER_APPLIED: 'filter.applied',
  BATCH_SUMMARY: 'batch.summary',
  BATCH_FAILED: 'batch.failed',
  ERROR_GENERIC: 'error.generic',
});

export const catalog = Object.freeze({
  en: {
    [MESSAGE_IDS.SAVE_SUCCEEDED]: 'Saved successfully.',
    [MESSAGE_IDS.SAVE_FAILED]: 'Save failed: {detail}.',
    [MESSAGE_IDS.FILTER_APPLIED]:
      'Filter applied: {count, plural, one {# matching record} other {# matching records}}.',
    [MESSAGE_IDS.BATCH_SUMMARY]:
      'Batch {batchId}: {succeeded, plural, one {# record succeeded} other {# records succeeded}}, {failed, plural, one {# record failed} other {# records failed}}.',
    [MESSAGE_IDS.BATCH_FAILED]: 'Batch {batchId} failed: {detail}.',
    [MESSAGE_IDS.ERROR_GENERIC]: 'An error occurred: {detail}.',
  },
  zh: {
    [MESSAGE_IDS.SAVE_SUCCEEDED]: '保存成功。',
    [MESSAGE_IDS.SAVE_FAILED]: '保存失败：{detail}。',
    [MESSAGE_IDS.FILTER_APPLIED]: '已应用筛选：{count} 条匹配记录。',
    [MESSAGE_IDS.BATCH_SUMMARY]: '批次 {batchId}：成功 {succeeded} 条，失败 {failed} 条。',
    [MESSAGE_IDS.BATCH_FAILED]: '批次 {batchId} 失败：{detail}。',
    [MESSAGE_IDS.ERROR_GENERIC]: '发生错误：{detail}。',
  },
  pl: {
    [MESSAGE_IDS.SAVE_SUCCEEDED]: 'Zapisano pomyślnie.',
    [MESSAGE_IDS.SAVE_FAILED]: 'Nie udało się zapisać: {detail}.',
    [MESSAGE_IDS.FILTER_APPLIED]:
      'Zastosowano filtr: {count, plural, one {# pasujący rekord} few {# pasujące rekordy} many {# pasujących rekordów} other {# pasującego rekordu}}.',
    [MESSAGE_IDS.BATCH_SUMMARY]:
      'Partia {batchId}: {succeeded, plural, one {# rekord udał się} few {# rekordy udały się} many {# rekordów udało się} other {# rekordu udało się}}, {failed, plural, one {# rekord nie udał się} few {# rekordy nie udały się} many {# rekordów nie udało się} other {# rekordu nie udało się}}.',
    [MESSAGE_IDS.BATCH_FAILED]: 'Partia {batchId} nie powiodła się: {detail}.',
    [MESSAGE_IDS.ERROR_GENERIC]: 'Wystąpił błąd: {detail}.',
  },
});
