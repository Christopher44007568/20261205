// Pure preview rendering: turns a region format + values into the local
// address text. No DOM access so it can be unit-tested under Node.

export function renderPreviewLines(format, values) {
  return format.preview.map((line) => {
    const parts = line.keys
      .map((key) => (values[key] ?? "").trim())
      .filter((part) => part.length > 0);
    return parts.join(line.sep ?? " ");
  }).filter((line) => line.length > 0);
}

export function renderPreviewText(format, values) {
  return renderPreviewLines(format, values).join("\n");
}

// Only the lines touched by changedKeys are recomputed; callers use the
// returned indices to update affected preview rows in place.
export function affectedLineIndices(format, changedKeys) {
  const changed = new Set(changedKeys);
  const indices = [];
  format.preview.forEach((line, index) => {
    if (line.keys.some((key) => changed.has(key))) {
      indices.push(index);
    }
  });
  return indices;
}

export function labelFor(field, locale) {
  return field.labels[locale] ?? field.labels.en ?? field.key;
}

export function placeholderFor(field, locale) {
  return field.placeholders?.[locale] ?? field.placeholders?.en ?? "";
}
