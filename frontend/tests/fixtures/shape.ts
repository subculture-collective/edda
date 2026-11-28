// These name which reply this is, so their values are part of the shape.
const discriminators = ['type', 'kind', 'event', 'rules_version'];
// The saved character JSON, passed through as stored. The web lists it generically.
const opaque = ['$.stats'];

// shapeOf lists each path in a JSON value with its type. Array items share one
// path, so an item field counts as present when any item has it.
function shapeOf(value: unknown, path = '$', key = '', out = new Set<string>()): Set<string> {
  if (Array.isArray(value)) {
    out.add(`${path}: array`);
    for (const item of value) shapeOf(item, `${path}[]`, key, out);
  } else if (value !== null && typeof value === 'object') {
    out.add(`${path}: object`);
    if (!opaque.includes(path)) for (const [name, child] of Object.entries(value)) shapeOf(child, `${path}.${name}`, name, out);
  } else {
    out.add(`${path}: ${discriminators.includes(key) ? JSON.stringify(value) : value === null ? 'null' : typeof value}`);
  }
  return out;
}

// shapeDrift reports the paths only one of the two replies has.
export function shapeDrift(server: unknown, fake: unknown) {
  const real = shapeOf(server), faked = shapeOf(fake);
  const without = (a: Set<string>, b: Set<string>) => [...a].filter(line => !b.has(line)).sort();
  return { onlyServer: without(real, faked), onlyFake: without(faked, real) };
}
