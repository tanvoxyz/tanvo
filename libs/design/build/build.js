// Generates gen/ts from tokens/, icons/ and strings/; run by
// pnpm nx run design:generate from libs/design. Other clients add their
// emitters here (Swift, Kotlin, Go) when they come.
import { rmSync } from "node:fs";
import { emitTs } from "./emit-ts.js";
import { readIcons } from "./icons.js";
import { readStrings } from "./strings.js";
import { readTokens } from "./tokens.js";

const tokens = await readTokens();
const icons = readIcons();
const strings = readStrings();

rmSync("gen", { recursive: true, force: true });
emitTs(tokens, icons, strings);
