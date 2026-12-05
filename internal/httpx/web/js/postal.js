// Postal validation mirrors the Go Validator. Compiled RegExp objects are
// memoized by pattern so a region switch reuses prior compilation work.

const patternCache = new Map();

function regexFor(pattern) {
  let re = patternCache.get(pattern);
  if (!re) {
    re = new RegExp(pattern);
    patternCache.set(pattern, re);
  }
  return re;
}

// Returns { valid, message }. Empty optional values are valid.
export function checkPostal(format, rawValue) {
  const rule = format.postal;
  const value = (rawValue ?? "").trim();
  if (value === "") {
    return rule.required
      ? { valid: false, message: "postal code is required" }
      : { valid: true, message: "" };
  }
  if (rule.maxLength && value.length > rule.maxLength) {
    return { valid: false, message: "postal code is too long" };
  }
  if (!regexFor(rule.pattern).test(value)) {
    return { valid: false, message: "postal code does not match the local format" };
  }
  return { valid: true, message: "" };
}

export function postalStatusKey(format) {
  return `${format.code}:${format.postal.pattern}:${format.postal.maxLength}:${format.postal.required}`;
}

// Required-field validation; missing values are reported, never filled with
// fabricated defaults.
export function validateRequired(format, values) {
  const errors = [];
  for (const field of format.fields) {
    const value = (values[field.key] ?? "").trim();
    if (field.required && value === "") {
      errors.push({ key: field.key, message: "this field is required" });
    }
  }
  const postal = checkPostal(format, values[format.postal.key]);
  if (!postal.valid) {
    errors.push({ key: format.postal.key, message: postal.message });
  }
  return { valid: errors.length === 0, errors };
}
