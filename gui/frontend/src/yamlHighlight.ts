// Syntax colours for the library file's YAML, line by line: a comment, a key,
// a string or a number or bool. The text comes out as spans the drawer renders
// as React text, so nothing in the file is ever read as markup.

export type YamlClass = 'y-c' | 'y-k' | 'y-s' | 'y-n';

/** A run of a line: cls is '' for text that gets no colour */
export interface YamlSpan {
  cls: YamlClass | '';
  text: string;
}

export type YamlLine = YamlSpan[];

// an optional "- " of a sequence item, then the key that starts a mapping line
const LEAD = /^\s*(?:-\s+)?/;
const KEY = /^([A-Za-z0-9_.-]+)(:)(?=\s|$)/;
const SCALAR = /^(true|false|-?\d+(\.\d+)?)$/;

/**
 * The highlighted lines of a text; an empty line has no spans. Joined, the spans' text is the
 * line itself. A CRLF file's \r is kept as plain text, so it never changes a value's class.
 */
export function highlight(text: string): YamlLine[] {
  return text.split('\n').map((line) => {
    const cr = line.endsWith('\r');
    const spans = highlightLine(cr ? line.slice(0, -1) : line);

    return (cr ? [...spans, plain('\r')] : spans).filter((s) => s.text !== '');
  });
}

function highlightLine(line: string): YamlLine {
  if (/^\s*#/.test(line)) {
    return [{ cls: 'y-c', text: line }];
  }

  const lead = LEAD.exec(line)![0];
  const rest = line.slice(lead.length);
  const key = KEY.exec(rest);
  if (key === null) {
    return [plain(lead), ...value(rest)];
  }

  return [plain(lead), { cls: 'y-k', text: key[1] }, plain(':'), ...value(rest.slice(key[0].length))];
}

/** A value and what follows it: the spaces, a quoted or plain scalar, and maybe a comment. Each piece keeps its own text. */
function value(all: string): YamlLine {
  const gap = /^\s*/.exec(all)![0];
  const text = all.slice(gap.length);
  if (text === '') {
    return [plain(all)];
  }
  if (text.startsWith('#')) {
    return [plain(gap), { cls: 'y-c', text }];
  }

  const quoted = quotedEnd(text);
  if (quoted !== -1) {
    return [plain(gap), { cls: 'y-s', text: text.slice(0, quoted) }, ...tail(text.slice(quoted))];
  }

  // a # is a comment only after a space: a URL's #fragment is part of its value
  const at = text.search(/\s#/);
  const body = at === -1 ? text : text.slice(0, at);

  return [plain(gap), { cls: scalarClass(body), text: body }, ...tail(at === -1 ? '' : text.slice(at))];
}

/** What follows a value: the spaces before a comment and the comment; anything else stays plain */
function tail(text: string): YamlLine {
  if (text === '') {
    return [];
  }

  const gap = /^\s*/.exec(text)![0];
  const rest = text.slice(gap.length);
  if (rest === '') {
    return [plain(gap)];
  }

  return rest.startsWith('#') ? [plain(gap), { cls: 'y-c', text: rest }] : [plain(text)];
}

/** A plain value that reads as a bool or a number is a number colour, any other a string; an empty value or a flow [] or {} gets none */
function scalarClass(body: string): YamlClass | '' {
  if (body === '' || body === '[]' || body === '{}') {
    return '';
  }

  return SCALAR.test(body) ? 'y-n' : 'y-s';
}

/** The index just past the quoted scalar the text opens with; -1 when it opens with none, or the quote never closes */
function quotedEnd(text: string): number {
  const quote = text[0];
  if (quote !== '"' && quote !== "'") {
    return -1;
  }

  for (let i = 1; i < text.length; i++) {
    if (quote === '"' && text[i] === '\\') {
      i++;
    } else if (text[i] === quote) {
      // a doubled single quote is an escaped one inside a single-quoted scalar
      if (quote === "'" && text[i + 1] === "'") {
        i++;
      } else {
        return i + 1;
      }
    }
  }

  return -1;
}

function plain(text: string): YamlSpan {
  return { cls: '', text };
}
