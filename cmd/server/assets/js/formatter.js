// Rendering engine for local preview. Missing parameters never abort the
// render: the placeholder stays verbatim and an issue is recorded.

import { parse, IcuError } from './parser.js';
import { pluralCategory } from './plural.js';

function formatValue(value) {
  if (value === null || value === undefined) return '';
  if (typeof value === 'number') return Number.isInteger(value) ? String(value) : String(value);
  if (typeof value === 'boolean') return String(value);
  return String(value);
}

class Renderer {
  constructor(locale, params) {
    this.locale = locale;
    this.params = params;
    this.issues = [];
    this.missing = new Set();
    this.pluralNumber = null;
  }

  render(nodes) {
    return nodes.map((n) => this.node(n)).join('');
  }

  node(node) {
    switch (node.kind) {
      case 'literal':
        return node.text;
      case 'pound':
        return this.pluralNumber === null ? '#' : this.pluralNumber;
      case 'var':
        return this.value(node.name);
      case 'select':
        return this.select(node);
      case 'plural':
        return this.plural(node);
      default:
        return '';
    }
  }

  value(name) {
    if (!Object.prototype.hasOwnProperty.call(this.params, name)) {
      this.missing.add(name);
      return `{${name}}`;
    }
    return formatValue(this.params[name]);
  }

  intValue(name) {
    const v = this.params[name];
    if (typeof v !== 'number' || !Number.isFinite(v)) return [0, false];
    return [Math.trunc(v), true];
  }

  select(node) {
    const has = Object.prototype.hasOwnProperty.call(this.params, node.name);
    if (!has) this.missing.add(node.name);
    const key = has ? String(this.params[node.name]) : '';
    const fallback = node.options.find((o) => o.selector === 'other');
    const hit = node.options.find((o) => o.selector === key);
    return this.render((hit || fallback || { nodes: [] }).nodes);
  }

  plural(node) {
    let [n, ok] = this.intValue(node.name);
    if (!ok) {
      this.missing.add(node.name);
      n = 0;
    }
    const matched = n - node.offset;
    const exact = `=${n}`;
    const category = pluralCategory(this.locale, matched);
    const fallback = node.options.find((o) => o.selector === 'other');
    const hit = node.options.find((o) => o.selector === exact || o.selector === category) || fallback;
    if (!hit) return '';
    const prev = this.pluralNumber;
    this.pluralNumber = String(matched);
    const out = this.render(hit.nodes);
    this.pluralNumber = prev;
    return out;
  }

  result(source) {
    try {
      const nodes = parse(source);
      const text = this.render(nodes);
      for (const name of [...this.missing].sort()) {
        this.issues.push({ kind: 'missing_variable', message: `missing variable: ${name}`, name });
      }
      return { text, issues: this.issues };
    } catch (err) {
      if (err instanceof IcuError) {
        return { text: '', issues: [{ kind: 'syntax', message: err.message }] };
      }
      throw err;
    }
  }
}

export function format(source, locale, params) {
  return new Renderer(locale, params || {}).result(source);
}
