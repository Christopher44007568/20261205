// Instant validation. Missing variables, extra variables and missing plural
// branches are reported as distinct diagnostic kinds across nested messages.

import { parse, IcuError } from './parser.js';
import { requiredPluralCategories } from './plural.js';

const KIND = {
  syntax: 'syntax',
  missingVar: 'missing_variable',
  extraVar: 'extra_variable',
  missingPlural: 'missing_plural_branch',
  missingSelect: 'missing_select_branch',
};

function missingPlural(node, locale, path) {
  const keywords = new Set();
  const exact = new Set();
  for (const opt of node.options) {
    if (opt.selector.startsWith('=')) exact.add(opt.selector);
    else keywords.add(opt.selector);
  }
  const diags = [];
  for (const cat of requiredPluralCategories(locale)) {
    if (keywords.has(cat)) continue;
    let message = `missing plural branch: ${cat}`;
    if (cat === 'one' && exact.has('=1')) {
      message = "missing plural keyword branch 'one' (only exact =1 present)";
    }
    diags.push({
      kind: KIND.missingPlural,
      severity: 'error',
      message,
      name: node.name,
      selector: cat,
      pos: node.pos,
      path: [...path],
    });
  }
  return diags;
}

function missingSelect(node, path) {
  if (node.options.some((o) => o.selector === 'other')) return [];
  return [{
    kind: KIND.missingSelect,
    severity: 'error',
    message: "select argument requires an 'other' branch",
    name: node.name,
    selector: 'other',
    pos: node.pos,
    path: [...path],
  }];
}

export function validate(source, locale, paramNames) {
  let nodes;
  try {
    nodes = parse(source);
  } catch (err) {
    if (err instanceof IcuError) {
      return {
        valid: false,
        diagnostics: [{ kind: KIND.syntax, severity: 'error', message: err.message, pos: err.pos }],
        variables: [],
      };
    }
    throw err;
  }
  const provided = new Set(paramNames);
  const used = new Set();
  const diags = [];

  const check = (ns, path) => {
    ns.forEach((node, idx) => {
      const nextPath = [...path, idx];
      if (node.kind === 'var' || node.kind === 'plural' || node.kind === 'select') {
        used.add(node.name);
        if (!provided.has(node.name)) {
          diags.push({
            kind: KIND.missingVar,
            severity: 'error',
            message: `missing variable: ${node.name}`,
            name: node.name,
            pos: node.pos,
            path: [...path],
          });
        }
      }
      if (node.kind === 'plural') diags.push(...missingPlural(node, locale, path));
      if (node.kind === 'select') diags.push(...missingSelect(node, path));
      for (const opt of node.options || []) check(opt.nodes, nextPath);
    });
  };
  check(nodes, []);

  for (const name of provided) {
    if (!used.has(name)) {
      diags.push({
        kind: KIND.extraVar,
        severity: 'warning',
        message: `extra variable not used in message: ${name}`,
        name,
      });
    }
  }
  const rank = { syntax: 0, missing_variable: 1, extra_variable: 2, missing_plural_branch: 3, missing_select_branch: 4 };
  diags.sort((a, b) => (rank[a.kind] - rank[b.kind]) || (a.pos - b.pos));
  const valid = diags.every((d) => d.severity !== 'error');
  return { valid, diagnostics: diags, variables: [...used].sort() };
}

export const DIAGNOSTIC_KIND = KIND;
