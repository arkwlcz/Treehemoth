// Path rendering and query serialisation for the supported query languages.
// Builder model (language independent):
//   step = { axis: 'child'|'desc', name: string ('' = array items, '*' = any), index: '' | number, conds: [cond] }
//   cond = { field: string ('' = own value, 'a/b', '@attr'), op: 'eq'|'ne'|..., value: string }

const IDENT = /^[A-Za-z_$][\w$]*$/;

function jsonSeg(name) {
  return IDENT.test(name) ? `.${name}` : `['${name.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}']`;
}

/** Human readable path of a node from its segments. */
export function pathString(segments, lang) {
  if (lang === 'xpath') {
    if (!segments.length) return '/';
    return segments.map((s) => `/${s.name}${s.nameIndex >= 0 ? `[${s.nameIndex + 1}]` : ''}`).join('');
  }
  let out = '$';
  segments.forEach((s, i) => {
    if (i === 0 && !s.name) {
      if (s.index > 0) out = `$/*line ${s.index + 1}*/`;
      return;
    }
    out += s.name ? jsonSeg(s.name) : `[${s.index}]`;
  });
  return out;
}

/** Convert node path segments into builder steps. */
export function stepsFromSegments(segments, lang, exact) {
  const steps = [];
  segments.forEach((s, i) => {
    if (lang === 'jsonpath') {
      if (i === 0 && !s.name) return; // top-level value = "$"
      if (!s.name) {
        steps.push({ axis: 'child', name: '', index: exact ? s.index : '', conds: [] });
        return;
      }
      steps.push({ axis: 'child', name: s.name, index: '', conds: [] });
    } else {
      steps.push({ axis: 'child', name: s.name, index: exact && s.nameIndex >= 0 ? s.nameIndex : '', conds: [] });
    }
  });
  return steps;
}

function literal(v) {
  const s = String(v ?? '');
  if (/^-?\d+(\.\d+)?$/.test(s.trim())) return s.trim();
  if (!s.includes("'")) return `'${s}'`;
  return `"${s.replace(/"/g, '\\"')}"`;
}

function reEscape(s) {
  return String(s).replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');
}

const XOPS = { eq: '=', ne: '!=', lt: '<', le: '<=', gt: '>', ge: '>=' };

function xcond(c) {
  const f = c.field || '.';
  switch (c.op) {
    case 'exists': return f;
    case 'notexists': return `not(${f})`;
    case 'contains': return `contains(${f}, ${literal(c.value)})`;
    case 'starts': return `starts-with(${f}, ${literal(c.value)})`;
    case 'regex': return `matches(${f}, ${literal(c.value)})`;
    default: return `${f} ${XOPS[c.op] || '='} ${literal(c.value)}`;
  }
}

function jfield(f) {
  if (!f) return '@';
  return `@${f.split('/').filter(Boolean).map((p) => (IDENT.test(p) ? `.${p}` : `['${p}']`)).join('')}`;
}

function jliteral(v) {
  const s = String(v ?? '').trim();
  if (/^-?\d+(\.\d+)?$/.test(s) || s === 'true' || s === 'false' || s === 'null') return s;
  return `'${String(v ?? '').replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;
}

const JOPS = { eq: '==', ne: '!=', lt: '<', le: '<=', gt: '>', ge: '>=' };

function jcond(c) {
  const f = jfield(c.field);
  switch (c.op) {
    case 'exists': return f;
    case 'notexists': return `!${f}`;
    case 'contains': return `${f} =~ /${reEscape(c.value)}/`;
    case 'starts': return `${f} =~ /^${reEscape(c.value)}/`;
    case 'regex': return `${f} =~ /${c.value}/`;
    default: return `${f} ${JOPS[c.op] || '=='} ${jliteral(c.value)}`;
  }
}

const hasIndex = (s) => s.index !== '' && s.index !== null && s.index !== undefined && !Number.isNaN(Number(s.index));

/** Serialise builder steps into a query expression. */
export function buildQuery(steps, lang) {
  if (lang === 'xpath') {
    if (!steps.length) return '/';
    return steps.map((s) => {
      let out = (s.axis === 'desc' ? '//' : '/') + (s.name || '*');
      const conds = s.conds.filter((c) => c.op);
      if (conds.length) out += `[${conds.map(xcond).join(' and ')}]`;
      if (hasIndex(s)) out += `[${Number(s.index) + 1}]`;
      return out;
    }).join('');
  }
  let out = '$';
  for (const s of steps) {
    const desc = s.axis === 'desc';
    const conds = s.conds.filter((c) => c.op);
    if (s.name) out += desc ? `..${s.name === '*' ? '*' : jsonSeg(s.name).replace(/^\./, '')}` : (s.name === '*' ? '.*' : jsonSeg(s.name));
    else if (desc) out += '..';
    if (conds.length) out += `[?(${conds.map(jcond).join(' && ')})]`;
    else if (hasIndex(s)) out += `[${Number(s.index)}]`;
    else if (!s.name) out += '[*]';
  }
  return out;
}

/** Whether a JSON step combines conditions and index (unsupported). */
export function jsonIndexConflict(steps) {
  return steps.some((s) => hasIndex(s) && s.conds.some((c) => c.op));
}
