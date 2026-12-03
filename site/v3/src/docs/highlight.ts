/** What a piece of code is. Each has one colour, in Code.module.css. */
export type Kind = 'call' | 'word' | 'text' | 'name' | 'mark' | ''
export type Piece = { kind: Kind; text: string }

/** Colours one line. `more` says the line carries on from the one above it. */
export function highlight(line: string, lang: string, more = false): Piece[] {
  if (lang === 'sh') return shell(line, more)
  const rules = languages[lang]
  return rules ? read(line, rules) : [{ kind: '', text: line }]
}

type Rule = [RegExp, Kind | ((text: string, before: string) => Kind | Piece[])]

/** Takes the first rule that fits, again and again, until the line is used up. */
function read(line: string, rules: Rule[]): Piece[] {
  const out: Piece[] = []
  const add = (p: Piece) => {
    const last = out[out.length - 1]
    if (last?.kind === p.kind) last.text += p.text
    else out.push({ ...p })
  }
  let at = 0
  next: while (at < line.length) {
    for (const [pattern, is] of rules) {
      pattern.lastIndex = at
      const text = pattern.exec(line)?.[0]
      if (!text) continue
      const kind = typeof is === 'function' ? is(text, line.slice(0, at)) : is
      if (typeof kind === 'string') add({ kind, text })
      else kind.forEach(add)
      at += text.length
      continue next
    }
    add({ kind: '', text: line[at++] })
  }
  return out
}

const quoted = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/y
const marks: Rule = [/[{}()[\];,.:=<>+\-*!&|?@%/]+/y, 'mark']

/** The rules shared by every language with words, calls and numbers in it. */
function code(words: string, ...first: Rule[]): Rule[] {
  const rules: Rule[] = [
    ...first,
    // A variable's name in quotes, as in os.environ["PORT"], is a name and not a text.
    [quoted, (_, before) => (/(environ\[|[Ee]nv\()$/.test(before) ? 'name' : 'text')],
    [/\d[\d.]*\b/y, 'name'],
    [/(?:true|false|null|None|True|False|nil)\b/y, 'name'],
    // Buffer.from() is a call, though `from` is a keyword elsewhere.
    [new RegExp(`(?:${words})\\b`, 'y'), (_, before) => (before.endsWith('.') ? 'call' : 'word')],
    [/(?!JSON\b)[A-Z][A-Z0-9_]{2,}\b/y, 'name'],
    [/[A-Za-z_$][\w$]*(?=\()/y, 'call'],
    [/[A-Za-z_$][\w$]*/y, ''],
    marks,
  ]
  return rules
}

/** A text with code inside it: `Bearer ${token}`, f"Bearer {token}". */
const mixed = (text: string, hole: RegExp, rules: () => Rule[]): Piece[] =>
  text.split(hole).flatMap((part): Piece[] => (part.match(hole) ? read(part, rules()) : part ? [{ kind: 'text', text: part }] : []))

const js: Rule[] = code(
  'import|export|from|const|let|function|return|new|await|async|if|else|for|of|in|throw|try|catch',
  [/`(?:\\.|[^`\\])*`/y, (text) => mixed(text, /(\$\{[^}]*\})/, () => js)],
)
const py: Rule[] = code(
  'import|from|as|def|return|if|elif|else|for|in|raise|with|not|and|or|async|await|class',
  [/f"(?:\\.|[^"\\])*"/y, (text) => mixed(text, /(\{[^}]*\})/, () => py)],
)

const languages: Record<string, Rule[]> = {
  js,
  ts: js,
  py,
  go: code('package|import|func|return|if|else|for|range|var|const|type|struct|defer|go'),
  prisma: code('datasource|generator|model'),
  json: [[/"(?:\\.|[^"\\])*"(?=\s*:)/y, 'call'], [quoted, 'text'], [/-?\d[\d.]*\b|(?:true|false|null)\b/y, 'name'], marks],
  docker: [[/[A-Z]+(?=\s)/y, (text, before) => (before ? '' : [{ kind: 'word', text }])], [quoted, 'text'], [/[\w./:-]+/y, ''], marks],
  ini: [[/\[\w+\]/y, 'word'], [/[A-Z][A-Z0-9_]{2,}(?==)/y, 'name'], [/\w+(?==)/y, 'call'], [/=/y, 'mark'], [/[^=\s]+/y, 'text']],
  html: [[/<\/?/y, 'mark'], [/\/?>/y, 'mark'], [/[\w-]+(?=[^<]*>)/y, 'call'], [/[^<>]+/y, '']],
}

/** A command is the first word of a line, and the first one after a pipe, && or sudo. */
function shell(line: string, more: boolean): Piece[] {
  let first = !more
  const opens = (kind: Kind, then: boolean) => () => ((first = then), kind)
  return read(line, [
    [/\s+/y, ''],
    [/&&|\|\||[|;]/y, opens('mark', true)],
    [/\d?>>?|<|\\$/y, 'mark'],
    [/"?\$\w+"?/y, 'name'],
    [quoted, 'text'],
    [/[A-Z][A-Z0-9_]*=(?:"[^"]*"|'[^']*'|[^\s|;&]*)/y, (text) => {
      const at = text.indexOf('=')
      return [{ kind: 'name', text: text.slice(0, at) }, { kind: 'mark', text: '=' }, { kind: 'text', text: text.slice(at + 1) }]
    }],
    [/--?[A-Za-z][\w-]*/y, 'word'],
    [/[^\s|;&<>]+/y, (text, before) => {
      if (first && / -u $/.test(before)) return ''
      if (first) return (first = text === 'sudo'), 'call'
      return /^[A-Z][A-Z0-9_]{2,}$/.test(text) ? 'name' : ''
    }],
  ])
}
