#!/usr/bin/env node
/**
 * Compares the style guide (docs/style-guide/) with the code, both ways.
 * The same file is used in every site; what to compare is in guide.json:
 *
 *   tokens  { source, prefix?, watch, values: { guideName: [codeName, codeValue] }, unlisted: [codeName] }
 *           - each value must still be the one in `source`, and the one tokens.json shows
 *           - a colour with themes: the first theme is that value, and each other one must be a value
 *             that the code gives to the same name somewhere
 *           - a code name that matches `watch` must be in `values` or in `unlisted`
 *           rules: { guideName: [file, selector, property, value] }, for a value that is written
 *           in a rule and not in a variable; checked the same way, in the first rule that has it
 *           declare: [[find, name, value]], for code that is not CSS: `find` is a regular expression,
 *           `name` and `value` say what to make of its groups ("#$1"); it replaces `--name: value;`
 *   lists   [{ what, page, under: [headings], from: { dir, match, prefix?, grep? } }]
 *           - what the code has must be the first column of those tables, and nothing else
 *
 * Run it alone with `node scripts/check-guide.mjs`. Exit 1 on any difference.
 */
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const GUIDE = 'docs/style-guide';
const read = (path) => readFileSync(path, 'utf8');
const walk = (dir) =>
  readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)]
  );
// Spaces between two values stay: without them `0.19 340` and `0.19 34` both
// read `0.1934` once the zeros at the end of a decimal are dropped.
const squeeze = (value) =>
  value
    .toLowerCase()
    .trim()
    .replace(/\s+/g, ' ')
    .replace(/ ?([,()/]) ?/g, '$1')
    .replace(/(^|[^\d])\./g, '$10.')
    .replace(/(\.\d*?)0+(?=\D|$)/g, '$1')
    .replace(/\.(?=\D|$)/g, '');

/** What a reader of the guide sees: the largest size of a fluid value, in px. */
export function shown(value) {
  const largest =
    value
      .trim()
      .replace(/^min\((clamp\(.+\)),[^,()]+\)$/, '$1') // a fluid size with a cap for narrow screens
      .match(/^clamp\((.+)\)$/)?.[1]
      .split(',')
      .at(-1) ?? value;
  return squeeze(
    largest
      .trim()
      .replace(/^(-?[\d.]+)rem$/, (_, n) => `${+n * 16}px`)
      .replace(/^0px$/, '0')
  );
}

/** Every `--name: value;` of a stylesheet, in order, by name. */
export function allDeclarations(source, prefix = '--') {
  const found = new Map();
  const clean = source.replace(/\/\*[\s\S]*?\*\//g, '');
  for (const [, name, value] of clean.matchAll(
    new RegExp(`(?<=[\\s;{])${prefix}([\\w-]+)\\s*:\\s*([^;}]+)`, 'g')
  ))
    found.set(name, [...(found.get(name) ?? []), value.trim()]);
  return found;
}

/** The first value of each name (later ones are themes and media). */
export function declarations(source, prefix = '--') {
  return new Map(
    [...allDeclarations(source, prefix)].map(([name, [first]]) => [name, first])
  );
}

/** The text up to the brace that closes a block already open. */
function untilClosed(text) {
  let depth = 1;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === '{') depth++;
    if (text[i] === '}' && --depth === 0) return text.slice(0, i);
  }
  return text;
}

/** The same for code that is not CSS, by the patterns in `declare`. Lines that are only a comment do not count. */
export function declared(source, patterns) {
  const found = new Map();
  const clean = source.replace(/^\s*\/\/.*$/gm, '');
  for (const [find, name, value] of patterns)
    for (const groups of clean.matchAll(new RegExp(find, 'g'))) {
      const fill = (text) => text.replace(/\$(\d)/g, (_, n) => groups[n] ?? '');
      if (!found.has(fill(name))) found.set(fill(name), fill(value));
    }
  return found;
}

/** The value of a property in the first rule with exactly that selector (later ones are smaller screens).
 *  Write `@media (…) { .selector` for the first one inside that media query. */
export function ruleValue(source, selector, property) {
  const uncommented = source.replace(/\/\*[\s\S]*?\*\//g, '');
  const [, media, rule] = selector.match(/^(@media[^{]+\{)\s*(.+)$/) ?? [
    ,
    '',
    selector,
  ];
  if (!uncommented.includes(media)) return undefined;
  const clean = media
    ? uncommented.split(media).slice(1).map(untilClosed).join('\n')
    : uncommented;
  for (const [, selectors, body] of clean.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (!selectors.split(/,(?![^(]*\))/).some((s) => s.trim() === rule))
      continue;
    const value = body
      .split(';')
      .find((d) => d.split(':')[0].trim() === property);
    if (value) return value.slice(value.indexOf(':') + 1).trim();
  }
}

/** First-column `names` of the tables under one `## heading`. */
export function firstColumn(markdown, heading) {
  const section = markdown
    .split(/^## /m)
    .find((part) => part.split('\n')[0].trim() === heading);
  if (section === undefined) return null;
  return [...section.matchAll(/^\|\s*`([^`]+)`/gm)].map((m) => m[1]);
}

function checkTokens(
  { source, prefix = '--', declare, watch, values, rules = {}, unlisted = [] },
  tokensJson
) {
  const text = [source].flat().map(read).join('\n');
  const code = declare ? declared(text, declare) : declarations(text, prefix);
  const every = declare ? new Map() : allDeclarations(text, prefix);
  const drawn = new Map();
  for (const [family, group] of Object.entries(tokensJson)) {
    for (const t of group?.tokens ?? []) drawn.set(t.name, t.value);
    if (family === 'type')
      for (const g of group.groups)
        for (const s of g.styles) drawn.set(s.name, s.fontSize);
  }
  /** A name that only points at another name has the value of that other one. */
  const resolve = (value) => {
    const other = value?.match(
      new RegExp(`^var\\(${prefix}([\\w-]+)\\)$`)
    )?.[1];
    return code.has(other) ? resolve(code.get(other)) : value;
  };
  /** The same, for names inside a longer value, such as the colour of a shadow. */
  const whole = (value) =>
    value.replace(
      new RegExp(`var\\(${prefix}([\\w-]+)\\)`, 'g'),
      (same, other) => resolve(code.get(other)) ?? same
    );
  const problems = [];
  for (const [name, [codeName, expected]] of Object.entries(values)) {
    const now = /^var\(/.test(expected)
      ? code.get(codeName)
      : resolve(code.get(codeName));
    if (now === undefined)
      problems.push(`token ${name}: ${codeName} is no longer in the code`);
    else if (squeeze(now) !== squeeze(expected))
      problems.push(
        `token ${name}: the guide says ${expected}, the code says ${now}`
      );
    const themes = drawn.get(name);
    const [picture, ...others] =
      typeof themes === 'object' ? Object.values(themes) : [themes];
    const given = (every.get(codeName) ?? []).map((v) => shown(whole(v)));
    for (const other of others)
      if (!declare && !given.includes(shown(other)))
        problems.push(
          `token ${name}: tokens.json shows ${other} in another theme, and ${codeName} never has it in the code`
        );
    if (picture === undefined)
      problems.push(`token ${name}: not in tokens.json`);
    else if (
      typeof picture === 'string' &&
      !picture.startsWith('{') &&
      shown(picture) !== shown(whole(expected))
    )
      problems.push(
        `token ${name}: tokens.json shows ${picture}, guide.json says ${expected}`
      );
  }
  for (const [name, [file, selector, property, expected]] of Object.entries(
    rules
  )) {
    const where = `${selector} { ${property} }`;
    const now = ruleValue(read(file), selector, property);
    if (now === undefined)
      problems.push(`token ${name}: ${where} is no longer in ${file}`);
    else if (squeeze(now) !== squeeze(expected))
      problems.push(
        `token ${name}: the guide says ${expected}, ${where} says ${now}`
      );
    const picture = drawn.get(name);
    if (picture === undefined)
      problems.push(`token ${name}: not in tokens.json`);
    else if (
      ![expected, ...expected.split(/[\s/]+/)].some(
        (part) => shown(part) === shown(picture)
      )
    )
      problems.push(
        `token ${name}: tokens.json shows ${picture}, guide.json says ${expected}`
      );
  }
  for (const name of drawn.keys())
    if (!(name in values) && !(name in rules))
      problems.push(
        `token ${name}: in tokens.json, but guide.json does not say where it comes from`
      );
  const known = new Set([
    ...Object.values(values).map(([codeName]) => codeName),
    ...unlisted,
  ]);
  for (const name of code.keys())
    if (new RegExp(watch).test(name) && !known.has(name))
      problems.push(`token ${name}: new in the code, missing from the guide`);
  for (const name of unlisted)
    if (!code.has(name))
      problems.push(
        `token ${name}: in guide.json as unlisted, but no longer in the code`
      );
  return problems;
}

function checkList({ what, page, under, from }) {
  const files = walk(from.dir);
  const pattern = new RegExp(from.match);
  const names = from.grep
    ? files
        .filter((f) => pattern.test(f))
        .flatMap((f) =>
          [...read(f).matchAll(new RegExp(from.grep, 'g'))].map((m) => m[1])
        )
    : files
        .map(
          (f) =>
            f
              .slice(from.dir.length + 1)
              .replaceAll('\\', '/')
              .match(pattern)?.[1]
        )
        .filter(Boolean);
  const code = new Set(names.map((n) => (from.prefix ?? '') + n));
  const guide = [];
  for (const heading of under) {
    const column = firstColumn(read(join(GUIDE, page)), heading);
    if (column === null) return [`${what}: no section «${heading}» in ${page}`];
    guide.push(...column);
  }
  if (code.size === 0)
    return [
      `${what}: nothing found in the code; the rule in guide.json is wrong`,
    ];
  return [
    ...[...code]
      .filter((n) => !guide.includes(n))
      .map((n) => `${what} ${n}: in the code, missing from ${page}`),
    ...guide
      .filter((n) => !code.has(n))
      .map((n) => `${what} ${n}: in ${page}, no longer in the code`),
  ];
}

export function checkGuide() {
  const guide = JSON.parse(read(join(GUIDE, 'guide.json')));
  return [
    ...checkTokens(guide.tokens, JSON.parse(read(join(GUIDE, 'tokens.json')))),
    ...guide.lists.flatMap(checkList),
  ];
}

if (process.argv[1]?.endsWith('check-guide.mjs')) {
  const problems = checkGuide();
  if (problems.length) {
    console.error(
      `The style guide and the code disagree (${problems.length}):\n  ${problems.join('\n  ')}\nChange the guide in the same pull request: ${GUIDE}/`
    );
    process.exit(1);
  }
  console.log('The style guide matches the code.');
}
