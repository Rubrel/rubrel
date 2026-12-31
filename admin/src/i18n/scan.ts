import ts from "typescript";

// Reads the messages of the admin from its source, for the test that asks a translation of each: most
// catalogs are constants of the chunk that shows them, which nothing else can import.

export type Scan = {
  // Every message handed to format(), by the place of its text.
  messages: Map<string, string>;
  // Calls whose message cannot be read from the source, which would stay untranslated unnoticed.
  unresolved: string[];
};

type Declared = Map<string, ts.Expression>;

const unwrap = (node: ts.Expression): ts.Expression =>
  ts.isAsExpression(node) || ts.isSatisfiesExpression(node) || ts.isParenthesizedExpression(node)
    ? unwrap(node.expression)
    : node;

// Every text of an expression: a literal, a choice between two, or an object of them.
function textsOf(raw: ts.Expression, declared: Declared): ts.StringLiteralLike[] | undefined {
  const node = unwrap(raw);
  if (ts.isStringLiteralLike(node)) return [node];
  if (ts.isConditionalExpression(node)) {
    const [yes, no] = [textsOf(node.whenTrue, declared), textsOf(node.whenFalse, declared)];
    return yes && no && [...yes, ...no];
  }
  if (ts.isObjectLiteralExpression(node)) {
    const all = node.properties.map((p) =>
      ts.isPropertyAssignment(p)
        ? textsOf(p.initializer, declared)
        : ts.isSpreadAssignment(p)
          ? textsOf(p.expression, declared)
          : undefined,
    );
    return all.every((texts) => texts !== undefined) ? all.flat() : undefined;
  }
  // words[key] and words.key may be any message of the catalog.
  if (ts.isElementAccessExpression(node) || ts.isPropertyAccessExpression(node)) {
    return textsOf(node.expression, declared);
  }
  const value = ts.isIdentifier(node) && declared.get(node.text);
  return value ? textsOf(value, new Map([...declared].filter(([name]) => name !== node.text))) : undefined;
}

const isParameter = (node: ts.Expression, call: ts.Node): boolean => {
  let root = unwrap(node);
  while (ts.isElementAccessExpression(root) || ts.isPropertyAccessExpression(root)) root = root.expression;
  for (let at = call.parent; at; at = at.parent) {
    if (ts.isFunctionLike(at) && at.parameters.some((p) => p.name.getText() === root.getText())) return true;
  }
  return false;
};

export function scan(files: Record<string, string>): Scan {
  const found: Scan = { messages: new Map(), unresolved: [] };
  for (const [name, source] of Object.entries(files)) {
    const file = ts.createSourceFile(name, source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    const declared: Declared = new Map();
    const place = (node: ts.Node) =>
      `${name}:${file.getLineAndCharacterOfPosition(node.getStart()).line + 1}`;
    const visit = (node: ts.Node) => {
      if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.initializer) {
        declared.set(node.name.text, node.initializer);
      }
      ts.forEachChild(node, visit);
    };
    visit(file);
    const read = (node: ts.Node) => {
      if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.arguments[0] &&
        // words() of the editor takes a catalog; the admin's own helper of that name takes a key.
        (node.expression.text === "format" ||
          (node.expression.text === "words" && ts.isObjectLiteralExpression(node.arguments[0])))
      ) {
        const [message] = node.arguments;
        const texts = textsOf(message, declared);
        texts?.forEach((text) => found.messages.set(text.text, place(text)));
        // A helper that formats the catalog it is given: the calls of the helper are read instead.
        if (!texts && !isParameter(message, node)) found.unresolved.push(place(node));
      }
      ts.forEachChild(node, read);
    };
    read(file);
  }
  return found;
}
