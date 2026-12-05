// ICU-MessageFormat-style formatter mirroring backend/internal/i18n.

import { catalog, MESSAGE_IDS } from './catalog.js';
import { selectPlural } from './plural.js';

function matchBrace(template, openIndex) {
  let depth = 0;
  for (let i = openIndex; i < template.length; i += 1) {
    if (template[i] === '{') depth += 1;
    if (template[i] === '}') {
      depth -= 1;
      if (depth === 0) return { closeIndex: i, inner: template.slice(openIndex + 1, i) };
    }
  }
  throw new Error(`i18n: unbalanced '{' in template ${JSON.stringify(template)}`);
}

function splitTopLevelCommas(text) {
  const parts = [];
  let depth = 0;
  let start = 0;
  for (let i = 0; i < text.length; i += 1) {
    const ch = text[i];
    if (ch === '{') depth += 1;
    if (ch === '}' && depth > 0) depth -= 1;
    if (ch === ',' && depth === 0) {
      parts.push(text.slice(start, i));
      start = i + 1;
    }
  }
  parts.push(text.slice(start));
  return parts;
}

function renderNodes(template, locale, args, hashValue = null) {
  const output = [];
  let text = '';
  let i = 0;
  const flush = () => {
    if (text) {
      output.push(text);
      text = '';
    }
  };
  while (i < template.length) {
    const ch = template[i];
    if (ch === '{') {
      flush();
      const { closeIndex, inner } = matchBrace(template, i);
      const parts = splitTopLevelCommas(inner).map((part) => part.trim());
      if (parts.length === 1) {
        if (!(parts[0] in args)) {
          throw new Error(`i18n: missing argument ${JSON.stringify(parts[0])}`);
        }
        output.push(String(args[parts[0]]));
      } else if (parts[1] === 'plural') {
        const argName = parts[0];
        if (!(argName in args)) {
          throw new Error(`i18n: missing plural argument ${JSON.stringify(argName)}`);
        }
        const value = String(args[argName]);
        const wanted = selectPlural(locale, value);
        output.push(...renderPluralBranch(parts.slice(2).join(','), locale, args, wanted, value));
      } else {
        throw new Error(`i18n: unsupported placeholder {${inner}}`);
      }
      i = closeIndex + 1;
    } else if (ch === '#' && hashValue !== null) {
      flush();
      output.push(hashValue);
      i += 1;
    } else {
      text += ch;
      i += 1;
    }
  }
  flush();
  return output;
}

function renderPluralBranch(optionsText, locale, args, wanted, hashValue) {
  let rest = optionsText.trim();
  const branches = new Map();
  while (rest.length > 0) {
    rest = rest.replace(/^\s+/, '');
    const space = rest.search(/\s/);
    if (space < 0) throw new Error(`i18n: malformed plural branch ${JSON.stringify(rest)}`);
    const category = rest.slice(0, space);
    rest = rest.slice(space).replace(/^\s+/, '');
    if (rest[0] !== '{') throw new Error(`i18n: plural branch ${category} has no body`);
    const { closeIndex, inner } = matchBrace(rest, 0);
    branches.set(category, inner);
    rest = rest.slice(closeIndex + 1);
  }
  const body = branches.has(wanted) ? branches.get(wanted) : branches.get('other');
  return renderNodes(body, locale, args, hashValue);
}

export function formatMessage(locale, messageId, args = {}) {
  const messages = catalog[locale];
  if (!messages) throw new Error(`i18n: unsupported locale ${JSON.stringify(locale)}`);
  const template = messages[messageId];
  if (template === undefined) {
    throw new Error(`i18n: unknown message ${JSON.stringify(messageId)} for locale ${JSON.stringify(locale)}`);
  }
  return renderNodes(template, locale, args).join('');
}

export { MESSAGE_IDS };
