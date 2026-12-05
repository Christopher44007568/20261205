// renderBatchList applies a batch update to a record list without ever
// leaving a partial layout behind: all DOM work happens on an offscreen
// clone, and the real list is replaced in a single synchronous swap.
// If any record fails mid-way, the original list stays untouched.

export class BatchRenderError extends Error {
  constructor(failures) {
    super(`batch render failed for ${failures.length} record(s)`);
    this.name = 'BatchRenderError';
    this.failures = failures;
  }
}

export function renderBatchList(listElement, records, transform) {
  const fragment = document.createDocumentFragment();
  const failures = [];

  for (let index = 0; index < records.length; index += 1) {
    try {
      const node = listElement.firstElementChild
        ? listElement.firstElementChild.cloneNode(false)
        : document.createElement('li');
      transform(node, records[index], index);
      fragment.appendChild(node);
    } catch (cause) {
      failures.push({ index, record: records[index], cause });
    }
  }

  if (failures.length > 0) {
    // No mutation of the live list has happened: layout stays intact.
    throw new BatchRenderError(failures);
  }

  listElement.replaceChildren(fragment);
  return listElement;
}
