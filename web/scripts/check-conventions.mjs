import { readdir, readFile } from "node:fs/promises";
import path from "node:path";

// CollectSource recursively lists editable frontend source files.
async function collectSource(directory) {
  const entries = await readdir(directory, { withFileTypes: true });
  const files = await Promise.all(
    entries.map(async (entry) => {
      const target = path.join(directory, entry.name);
      return entry.isDirectory() ? collectSource(target) : [target];
    }),
  );
  return files.flat().filter((file) => /\.(jsx?|tsx?|css)$/.test(file));
}

const files = await collectSource("src");
const violations = [];
for (const file of files) {
  const text = await readFile(file, "utf8");
  const lines = text.trimEnd().split(/\r?\n/).length;
  if (lines > 300) violations.push(`${file}: ${lines} lines exceeds 300`);
  if (/\bfetch\s*\(/.test(text)) violations.push(`${file}: direct fetch call`);
  if (
    file.endsWith(".tsx") &&
    !file.includes(`${path.sep}components${path.sep}ui${path.sep}`) &&
    /<(button|input|textarea|select|dialog|details|summary|label)\b/.test(text)
  )
    violations.push(`${file}: native UI element outside shadcn components`);
}
if (violations.length) {
  console.error(violations.join("\n"));
  process.exitCode = 1;
} else {
  console.log(
    `Checked ${files.length} source files: line limit and request boundary passed.`,
  );
}
