// ICU MessageFormat subset parser (mirrors internal/icu in Go).

export class IcuError extends Error {
  constructor(message, pos) {
    super(message);
    this.name = 'IcuError';
    this.pos = pos;
  }
}

class Parser {
  constructor(src) {
    this.src = [...src];
    this.pos = 0;
    this.pound = false;
  }

  parse() {
    const nodes = this.readMessage(true);
    if (this.pos !== this.src.length) {
      throw new IcuError("unexpected '}'", this.pos);
    }
    return nodes;
  }

  readMessage(top) {
    const nodes = [];
    let literal = '';
    const flush = () => {
      if (literal) {
        nodes.push({ kind: 'literal', text: literal, pos: 0 });
        literal = '';
      }
    };
    while (this.pos < this.src.length) {
      const ch = this.src[this.pos];
      if (ch === '}') {
        if (top) throw new IcuError("unexpected '}'", this.pos);
        flush();
        return nodes;
      }
      if (ch === '{') {
        flush();
        nodes.push(this.readArgument());
      } else if (ch === "'") {
        literal += this.readQuote();
      } else if (ch === '#' && this.pound) {
        flush();
        nodes.push({ kind: 'pound', text: '#', pos: this.pos });
        this.pos += 1;
      } else {
        literal += ch;
        this.pos += 1;
      }
    }
    if (!top) throw new IcuError("unclosed '{': missing '}'", this.pos);
    flush();
    return nodes;
  }

  readQuote() {
    const start = this.pos;
    this.pos += 1;
    let out = '';
    while (this.pos < this.src.length) {
      const ch = this.src[this.pos];
      if (ch === "'") {
        if (this.src[this.pos + 1] === "'") {
          out += "'";
          this.pos += 2;
          continue;
        }
        this.pos += 1;
        return out;
      }
      out += ch;
      this.pos += 1;
    }
    throw new IcuError('unterminated quoted literal', start);
  }

  readArgument() {
    const start = this.pos;
    this.pos += 1;
    const name = this.readToken().trim();
    if (!name) throw new IcuError('missing variable name', start);
    this.skipSpaces();
    if (this.pos >= this.src.length) throw new IcuError("unclosed '{'", start);
    if (this.src[this.pos] === '}') {
      this.pos += 1;
      return { kind: 'var', name, options: [], offset: 0, pos: start };
    }
    if (this.src[this.pos] !== ',') {
      throw new IcuError("expected ',' after variable name", this.pos);
    }
    this.pos += 1;
    this.skipSpaces();
    const type = this.readToken();
    this.skipSpaces();
    if (this.src[this.pos] === ',') this.pos += 1;
    if (type === 'plural' || type === 'select') {
      return this.readBranch(name, type, start);
    }
    throw new IcuError(`unsupported argument type '${type}'`, this.pos);
  }

  readBranch(name, type, start) {
    const node = { kind: type, name, options: [], offset: 0, pos: start };
    this.skipSpaces();
    if (type === 'plural') {
      while (this.matchWord('offset:')) {
        this.skipSpaces();
        const tok = this.readToken().trim();
        const n = Number(tok);
        if (!Number.isInteger(n)) throw new IcuError('invalid plural offset', this.pos);
        node.offset = n;
        this.skipSpaces();
      }
    }
    for (;;) {
      this.skipSpaces();
      if (this.pos >= this.src.length) {
        throw new IcuError('unclosed plural/select argument', start);
      }
      if (this.src[this.pos] === '}') {
        this.pos += 1;
        if (node.options.length === 0) {
          throw new IcuError(`${type} argument has no branches`, start);
        }
        return node;
      }
      if (this.src[this.pos] === ',') {
        this.pos += 1;
        this.skipSpaces();
      }
      const selStart = this.pos;
      const selector = this.readToken().trim();
      if (!selector) throw new IcuError('missing branch selector', selStart);
      if (type === 'plural' && !validPluralSelector(selector)) {
        throw new IcuError(`invalid plural selector '${selector}'`, selStart);
      }
      this.skipSpaces();
      if (this.src[this.pos] !== '{') {
        throw new IcuError(`branch '${selector}' must start with '{'`, this.pos);
      }
      this.pos += 1;
      const prevPound = this.pound;
      this.pound = type === 'plural';
      const branchNodes = this.readMessage(false);
      this.pound = prevPound;
      if (this.src[this.pos] !== '}') {
        throw new IcuError(`missing '}' closing branch '${selector}'`, this.pos);
      }
      this.pos += 1;
      node.options.push({ selector, nodes: branchNodes, pos: selStart });
    }
  }

  readToken() {
    const start = this.pos;
    while (this.pos < this.src.length) {
      if ('{}, \t\n\r'.includes(this.src[this.pos])) break;
      this.pos += 1;
    }
    return this.src.slice(start, this.pos).join('');
  }

  skipSpaces() {
    while (' \t\n\r'.includes(this.src[this.pos])) this.pos += 1;
  }

  matchWord(word) {
    const chars = [...word];
    if (this.pos + chars.length > this.src.length) return false;
    for (let i = 0; i < chars.length; i += 1) {
      if (this.src[this.pos + i] !== chars[i]) return false;
    }
    this.pos += chars.length;
    return true;
  }
}

function validPluralSelector(selector) {
  if (['zero', 'one', 'two', 'few', 'many', 'other'].includes(selector)) return true;
  if (selector.startsWith('=')) return Number.isInteger(Number(selector.slice(1)));
  return false;
}

export function parse(src) {
  return new Parser(src).parse();
}
