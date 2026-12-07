// Documentation shell: fetches the repo's markdown, renders it, and upgrades
// thunky code blocks into editable, runnable snippets backed by the wasm
// runner. index.html?page=<id> selects a page.

"use strict";

// The language reference and the standard library reference are single files
// in the repository, which is how they are read on GitHub and handed to tools,
// but several pages each here. Each is cut at its level-2 headings: `key`
// names the page a heading starts, or returns null for a heading that stays
// inside the current page. Everything before the first keyed heading (title,
// contents, introduction) is the page with section "". See loadSplit.
const LANGUAGE_FILE = "docs/LANGUAGE.md";
const LANGUAGE_GROUP = "Language reference";
const STDLIB_FILE = "docs/STDLIB.md";
const STDLIB_GROUP = "Standard library";

const SPLIT_DOCS = {
    // "## 3. Programs and modules" starts page "3".
    [LANGUAGE_FILE]: h2 => (/^(\d+)\./.exec(h2.textContent) || [])[1] ?? null,
    // "## `list` — …" starts page "list"; "## Contents" and "## Conventions" do not.
    [STDLIB_FILE]: h2 => {
        const code = h2.firstElementChild;
        return code && code.nodeName === "CODE" && h2.firstChild === code ? code.textContent : null;
    },
};

// The modules documented in STDLIB.md, in its order: one page each.
const STDLIB_MODULES = [
    ["core", "core"], ["maybe", "maybe"], ["result", "result"], ["math", "math"],
    ["list", "list"], ["comb", "comb"], ["heap", "heap"], ["table", "table"],
    ["hashmap", "hashmap"], ["set", "set"], ["bit", "bit"],
    ["bigint", "bigint, bigfloat"], ["vec2", "vec2, vec3"], ["mat2", "mat2, mat3"],
    ["vector", "vector"], ["matrix", "matrix"], ["linsys", "linsys"],
    ["json", "json"], ["text", "text"],
];

// Pages, grouped for the sidebar. `file` is relative to the site root, which
// mirrors the repository layout (see web/build.sh). The language chapters'
// titles repeat LANGUAGE.md's headings, and the module pages STDLIB.md's;
// page-smoke.mjs checks they still match.
const PAGES = [
    { id: "home", title: "Overview", file: "README.md", group: "Thunky" },

    { id: "language", title: "Introduction", file: LANGUAGE_FILE, section: "", group: LANGUAGE_GROUP },
    { id: "lang1", title: "1. Design principles", file: LANGUAGE_FILE, section: "1", group: LANGUAGE_GROUP },
    { id: "lang2", title: "2. Running a program", file: LANGUAGE_FILE, section: "2", group: LANGUAGE_GROUP },
    { id: "lang3", title: "3. Programs and modules", file: LANGUAGE_FILE, section: "3", group: LANGUAGE_GROUP },
    { id: "lang4", title: "4. Lexical elements", file: LANGUAGE_FILE, section: "4", group: LANGUAGE_GROUP },
    { id: "lang5", title: "5. Grammar", file: LANGUAGE_FILE, section: "5", group: LANGUAGE_GROUP },
    { id: "lang6", title: "6. Types", file: LANGUAGE_FILE, section: "6", group: LANGUAGE_GROUP },
    { id: "lang7", title: "7. Type declarations", file: LANGUAGE_FILE, section: "7", group: LANGUAGE_GROUP },
    { id: "lang8", title: "8. Signatures and annotations", file: LANGUAGE_FILE, section: "8", group: LANGUAGE_GROUP },
    { id: "lang9", title: "9. Expressions", file: LANGUAGE_FILE, section: "9", group: LANGUAGE_GROUP },
    { id: "lang10", title: "10. Operators", file: LANGUAGE_FILE, section: "10", group: LANGUAGE_GROUP },
    { id: "lang11", title: "11. Lambdas and pattern matching", file: LANGUAGE_FILE, section: "11", group: LANGUAGE_GROUP },
    { id: "lang12", title: "12. Bindings: let", file: LANGUAGE_FILE, section: "12", group: LANGUAGE_GROUP },
    { id: "lang13", title: "13. Lists, strings, and other sugar", file: LANGUAGE_FILE, section: "13", group: LANGUAGE_GROUP },
    { id: "lang14", title: "14. Lazy evaluation", file: LANGUAGE_FILE, section: "14", group: LANGUAGE_GROUP },
    { id: "lang15", title: "15. Built-in functions", file: LANGUAGE_FILE, section: "15", group: LANGUAGE_GROUP },
    { id: "lang16", title: "16. Standard library", file: LANGUAGE_FILE, section: "16", group: LANGUAGE_GROUP },

    { id: "lib", title: "Introduction", file: STDLIB_FILE, section: "", group: STDLIB_GROUP },
    ...STDLIB_MODULES.map(([key, title]) =>
        ({ id: "lib" + key, title, file: STDLIB_FILE, section: key, group: STDLIB_GROUP, code: true })),

    { id: "tut", title: "Introduction", file: "docs/tutorial/README.md", group: "Tutorial" },
    { id: "tut1", title: "1. Getting started", file: "docs/tutorial/01-getting-started.md", group: "Tutorial" },
    { id: "tut2", title: "2. Functions", file: "docs/tutorial/02-functions-and-application.md", group: "Tutorial" },
    { id: "tut3", title: "3. Pipes & composition", file: "docs/tutorial/03-pipes-and-composition.md", group: "Tutorial" },
    { id: "tut4", title: "4. Data", file: "docs/tutorial/04-data.md", group: "Tutorial" },
    { id: "tut5", title: "5. Pattern matching", file: "docs/tutorial/05-pattern-matching.md", group: "Tutorial" },
    { id: "tut6", title: "6. Errors & debugging", file: "docs/tutorial/06-errors-and-debugging.md", group: "Tutorial" },
    { id: "tut7", title: "7. Let & recursion", file: "docs/tutorial/07-let-and-recursion.md", group: "Tutorial" },
    { id: "tut8", title: "8. The list library", file: "docs/tutorial/08-list-library.md", group: "Tutorial" },
    { id: "tut9", title: "9. Thinking functionally", file: "docs/tutorial/09-thinking-functionally.md", group: "Tutorial" },
    { id: "tut10", title: "10. Lazy evaluation", file: "docs/tutorial/10-lazy-evaluation.md", group: "Tutorial" },
    { id: "tut11", title: "11. Performance & space", file: "docs/tutorial/11-performance-and-space.md", group: "Tutorial" },
    { id: "tut12", title: "12. Standard library", file: "docs/tutorial/12-standard-library.md", group: "Tutorial" },
    { id: "tut13", title: "13. Point-free style", file: "docs/tutorial/13-point-free-style.md", group: "Tutorial" },
    { id: "tut14", title: "14. Modules", file: "docs/tutorial/14-modules.md", group: "Tutorial" },
    { id: "tut15", title: "15. A program end to end", file: "docs/tutorial/15-program-end-to-end.md", group: "Tutorial" },
];

// The implementation notes (docs/implementation/) are deliberately not part of
// the site: they document the compiler rather than the language, and are read
// alongside the source on GitHub.

// Fenced-block info strings that stay as plain, non-interactive code. Anything
// else (untagged, `thunky`, `th`) becomes an editable, runnable snippet;
// `thunky-static` is Thunky source that is a fragment rather than a whole
// program — highlighted and editable, but with no Run button.
const STATIC_LANGS = new Set(["text", "txt", "output", "ebnf", "bnf", "sh", "bash", "console", "go", "yaml", "json", "none"]);

function currentPage() {
    const id = new URLSearchParams(location.search).get("page") || "home";
    return PAGES.find(p => p.id === id) || PAGES[0];
}

// The sidebar folds by group: each group is a <details>, open when it holds the
// current page. A group the reader opens or closes stays that way across pages
// (sessionStorage), so browsing one reference does not keep collapsing another.
function buildSidebar(active) {
    const nav = document.getElementById("sidebar");
    const remembered = JSON.parse(sessionStorage.getItem("thunky-nav") || "{}");
    let currentGroup = null;
    let list = null;
    for (const page of PAGES) {
        if (page.group !== currentGroup) {
            currentGroup = page.group;
            const group = document.createElement("details");
            group.className = "nav-group";
            group.open = page.group === active.group || (remembered[page.group] ?? page.group === "Thunky");
            const name = page.group;
            group.addEventListener("toggle", () => {
                const state = JSON.parse(sessionStorage.getItem("thunky-nav") || "{}");
                state[name] = group.open;
                sessionStorage.setItem("thunky-nav", JSON.stringify(state));
            });
            const summary = document.createElement("summary");
            summary.textContent = currentGroup;
            group.appendChild(summary);
            list = document.createElement("ul");
            group.appendChild(list);
            nav.appendChild(group);
        }
        const li = document.createElement("li");
        const a = document.createElement("a");
        a.href = page.id === "home" ? "index.html" : "index.html?page=" + page.id;
        if (page.code) {
            const code = document.createElement("code");
            code.textContent = page.title;
            a.appendChild(code);
        } else {
            a.textContent = page.title;
        }
        if (page.id === active.id) {
            a.classList.add("active");
            a.setAttribute("aria-current", "page");
        }
        li.appendChild(a);
        list.appendChild(li);
    }
}

// GitHub-style slugs so intra-doc #anchors keep working: punctuation dropped,
// each space a dash (so "`core` — combinators" is "core--combinators").
function slugify(text) {
    return text.toLowerCase().replace(/[^\w\- ]+/g, "").trim().replace(/ /g, "-");
}

function addHeadingIds(root) {
    const used = new Set();
    for (const h of root.querySelectorAll("h1, h2, h3, h4, h5, h6")) {
        let slug = slugify(h.textContent);
        let n = 1;
        while (used.has(slug)) slug = slugify(h.textContent) + "-" + n++;
        used.add(slug);
        h.id = slug;
    }
}

// Where to send repository links the site does not host itself — the
// implementation notes, LICENSE, and any source file referenced from prose.
//
// web/build.sh substitutes the two placeholders; it is the single place the
// repository URL and branch are configured, so a rename or a transfer does not
// leave every doc link 404ing. The guards keep this file working when it is
// read straight off disk, unbuilt.
const REPO = "__REPO_URL__".startsWith("__") ? "https://github.com/Castux/thunky" : "__REPO_URL__";
const BRANCH = "__REPO_BRANCH__".startsWith("__") ? "master" : "__REPO_BRANCH__";
const REPO_BLOB = REPO + "/blob/" + BRANCH + "/";

// Rewrite relative links between the markdown files to ?page= URLs. Links are
// resolved against the linking page's own directory, so `../LANGUAGE.md` from a
// tutorial chapter and `docs/LANGUAGE.md` from the README both find the same
// page. A repo-relative link the site does not host goes to GitHub rather than
// 404ing.
//
// A link into a split document (the language or the library reference) goes
// to the page holding its anchor, which needs that document's anchor index
// (`split`, file → loadSplit's result). On such a page that includes bare
// #anchor links, which may point at another of its pages.
function rewriteLinks(root, fromFile, split) {
    const baseDir = fromFile.includes("/") ? fromFile.replace(/\/[^/]*$/, "") : "";
    const here = split[fromFile];
    const currentSection = here ? currentPage().section : null;
    for (const a of root.querySelectorAll("a[href]")) {
        const href = a.getAttribute("href");
        if (/^[a-z]+:/i.test(href)) continue;
        if (href.startsWith("#")) {
            if (currentSection === null) continue;
            const section = here.anchorSection.get(decodeURIComponent(href.slice(1)));
            if (section !== undefined && section !== currentSection) {
                a.setAttribute("href", "index.html?page=" + splitPage(fromFile, section).id + href);
            }
            continue;
        }
        const [pathPart, fragment] = href.split("#");
        if (!pathPart) continue;

        // Normalise "<baseDir>/<href>" by resolving . and .. segments.
        const segments = [];
        for (const seg of (baseDir ? baseDir + "/" : "").concat(decodeURIComponent(pathPart)).split("/")) {
            if (seg === "" || seg === ".") continue;
            if (seg === "..") segments.pop();
            else segments.push(seg);
        }
        const resolved = segments.join("/");

        if (SPLIT_DOCS[resolved]) {
            const section = (fragment && split[resolved] && split[resolved].anchorSection.get(decodeURIComponent(fragment))) || "";
            a.setAttribute("href", "index.html?page=" + splitPage(resolved, section).id + (fragment ? "#" + fragment : ""));
            continue;
        }

        const target = PAGES.find(p => p.file === resolved);
        if (target) {
            a.setAttribute("href", "index.html?page=" + target.id + (fragment ? "#" + fragment : ""));
        } else if (resolved) {
            a.setAttribute("href", REPO_BLOB + resolved.split("/").map(encodeURIComponent).join("/") +
                (fragment ? "#" + fragment : ""));
            a.setAttribute("target", "_blank");
            a.setAttribute("rel", "noopener");
        }
    }
}

// --- runnable snippets ---

// Shared editor settings. Thunky sources are indented with tabs, displayed
// four columns wide; Tab inserts a real tab rather than spaces.
//
// Binding Tab to indent means Tab no longer moves focus, which on a tutorial
// page holding dozens of these is a keyboard trap (WCAG 2.1.2). Esc blurs, so
// there is always a way out with the keyboard alone; the placeholder text under
// each editor says so.
const EDITOR_INDENT = {
    indentUnit: 4,
    tabSize: 4,
    indentWithTabs: true,
    extraKeys: {
        Tab: cm => cm.execCommand(cm.somethingSelected() ? "indentMore" : "insertTab"),
        "Shift-Tab": cm => cm.execCommand("indentLess"),
        Esc: cm => cm.getInputField().blur(),
    },
};

const OUTPUT_BUILTINS = /\b(show|peek|write|bwrite)\b/;

// A doc example is often a bare expression annotated with `-- result`
// comments. Running it verbatim would print nothing, so when a program never
// mentions an output builtin we run `show (<program>)` instead (keeping any
// import clause in front).
//
// `raw` opts out: a block tagged ```thunky-raw runs exactly as written, for
// the examples whose point is that they print nothing.
function autoShow(src, raw) {
    if (raw) return { src, wrapped: false };
    const stripped = src.replace(/('[^']*'|"[^"]*")/g, "''").replace(/--[^\n]*/g, "");
    if (OUTPUT_BUILTINS.test(stripped)) return { src, wrapped: false };
    if (/^\s*module\b|\bmodule\b/.test(stripped)) return { src, wrapped: false };

    const importClause = src.match(/^\s*import[\w\s,]*?\bin\b/);
    if (importClause) {
        return { src: importClause[0] + "\nshow (\n" + src.slice(importClause[0].length) + "\n)", wrapped: true };
    }
    return { src: "show (\n" + src + "\n)", wrapped: true };
}

// buildSnippet renders one editor box into `box`. opts:
//   value    initial source
//   runnable false for a read-only fragment (no Run button)
//   raw      run verbatim, without the show(...) wrapper
//   scratch  an empty try-it-yourself box: no Reset, a placeholder label
function buildSnippet(box, opts) {
    const original = opts.value;
    box.className = "snippet" + (opts.scratch ? " snippet-scratch" : "");

    if (opts.scratch) {
        const label = document.createElement("div");
        label.className = "snippet-label";
        label.textContent = "Try it yourself";
        box.appendChild(label);
    }

    const editorHost = document.createElement("div");
    editorHost.className = "snippet-editor";
    box.appendChild(editorHost);

    const editor = CodeMirror(editorHost, {
        value: original,
        mode: "thunky",
        theme: "thunky",
        readOnly: !opts.runnable,
        viewportMargin: Infinity,
        lineWrapping: true,
        ...EDITOR_INDENT,
    });
    editor.getWrapperElement().setAttribute("aria-label",
        opts.runnable
            ? "Editable Thunky snippet. Press Escape to leave the editor."
            : "Thunky code");

    if (!opts.runnable) return;

    const bar = document.createElement("div");
    bar.className = "snippet-bar";
    const runBtn = document.createElement("button");
    runBtn.textContent = "Run";
    bar.appendChild(runBtn);
    if (!opts.scratch) {
        const resetBtn = document.createElement("button");
        resetBtn.textContent = "Reset";
        resetBtn.addEventListener("click", () => {
            editor.setValue(original);
            output.hidden = true;
            note.textContent = "";
        });
        bar.appendChild(resetBtn);
    }
    const note = document.createElement("span");
    note.className = "snippet-note";
    bar.appendChild(note);
    box.appendChild(bar);

    const output = document.createElement("pre");
    output.className = "snippet-output";
    output.hidden = true;
    // Output appears without the focus moving, so announce it.
    output.setAttribute("role", "log");
    output.setAttribute("aria-live", "polite");
    box.appendChild(output);

    runBtn.addEventListener("click", async () => {
        if (editor.getValue().trim() === "") return;
        const { src, wrapped } = autoShow(editor.getValue(), opts.raw);
        note.textContent = wrapped ? "showing final value" : "";
        output.hidden = false;
        output.textContent = "";
        output.classList.add("running");
        let got = "";
        const result = await ThunkyRunner.run(src, {
            path: "snippet.þ",
            onOutput: text => { got += text; output.textContent = got; },
        });
        output.classList.remove("running");
        if (result.cancelled) return;
        output.textContent = describeRun(got, result) || "(no output)";
    });

    editor.setOption("extraKeys", {
        ...EDITOR_INDENT.extraKeys,
        "Ctrl-Enter": () => runBtn.click(),
        "Cmd-Enter": () => runBtn.click(),
    });
}

// describeRun renders a finished run: whatever the program printed, plus a
// note only when something went wrong that the output does not already
// explain. The compiler and runtime write their own diagnostics to
// stdout/stderr, which the worker forwards, so a failing program's error text
// is already in `got` — appending "[host error]" on top of it would be noise.
function describeRun(got, result) {
    if (result.timedOut) {
        return got + (got ? "\n" : "") + "[stopped: exceeded the time limit]";
    }
    if (result.hostError) {
        return got + (got ? "\n" : "") + "[could not run: " + result.hostError + "]";
    }
    if (result.exitCode) {
        // A located diagnostic was already printed; only say so if it was not.
        return got || "[exited with status " + result.exitCode + "]";
    }
    return got;
}

function upgradeCodeBlocks(root) {
    for (const pre of [...root.querySelectorAll("pre")]) {
        const code = pre.querySelector("code");
        if (!code) continue;
        const langMatch = (code.className || "").match(/language-([\w-]+)/);
        const lang = langMatch ? langMatch[1] : "";
        if (STATIC_LANGS.has(lang)) continue;
        const box = document.createElement("div");
        pre.replaceWith(box);
        buildSnippet(box, {
            value: code.textContent.replace(/\n$/, ""),
            runnable: lang !== "thunky-static",
            raw: lang === "thunky-raw",
        });
    }
}

// Give every exercise a blank editor to attempt it in, placed just before the
// folded solution so the reader writes an answer before revealing one. The
// markdown stays free of empty code blocks, which would render as noise on
// GitHub.
function addScratchEditors(root) {
    for (const details of [...root.querySelectorAll("details")]) {
        const box = document.createElement("div");
        details.parentNode.insertBefore(box, details);
        buildSnippet(box, { value: "", runnable: true, scratch: true });
    }
}

// --- the references, split into pages ---

function splitPage(file, section) {
    return PAGES.find(p => p.file === file && p.section === section)
        || PAGES.find(p => p.file === file && p.section === "");
}

async function fetchText(file) {
    const resp = await fetch(encodeURI(file));
    if (!resp.ok) throw new Error(resp.status);
    return resp.text();
}

// Renders a whole split document once, so heading ids are exactly the ones the
// full document has on GitHub (duplicate headings get the same -1, -2
// suffixes), then cuts it at each keyed "## " heading (SPLIT_DOCS).
const splitPromises = {};
function loadSplit(file) {
    splitPromises[file] ??= fetchText(file).then(md => {
        const whole = document.createElement("div");
        whole.innerHTML = marked.parse(md);
        addHeadingIds(whole);
        const sections = new Map([["", []]]);
        let current = sections.get("");
        for (const node of [...whole.childNodes]) {
            const key = node.nodeName === "H2" ? SPLIT_DOCS[file](node) : null;
            if (key !== null) {
                current = [];
                sections.set(key, current);
            }
            current.push(node);
        }
        const anchorSection = new Map();
        for (const [key, nodes] of sections) {
            for (const node of nodes) {
                if (node.nodeType !== Node.ELEMENT_NODE) continue;
                if (node.id) anchorSection.set(node.id, key);
                for (const el of node.querySelectorAll("[id]")) anchorSection.set(el.id, key);
            }
        }
        return { sections, anchorSection };
    });
    return splitPromises[file];
}

// The split documents a page needs the anchor index of: its own, and those its
// markdown links to.
async function loadSplitsFor(file, md) {
    const split = {};
    for (const doc of Object.keys(SPLIT_DOCS)) {
        if (doc === file || md.includes(doc.replace(/^.*\//, ""))) split[doc] = await loadSplit(doc);
    }
    return split;
}

async function main() {
    const page = currentPage();
    document.title = page.id === "home" ? "Thunky (Þunky)"
        : page.group === LANGUAGE_GROUP ? page.title + " — Thunky language reference"
        : page.group === STDLIB_GROUP ? page.title + " — Thunky standard library"
        : page.title + " — Thunky";
    buildSidebar(page);

    const content = document.getElementById("content");
    let split = {};
    try {
        if (SPLIT_DOCS[page.file]) {
            const doc = await loadSplit(page.file);
            // An anchor that lives on another page of the document (an old
            // ?page=language#… link, or a hand-typed one) goes to that page.
            const wanted = doc.anchorSection.get(decodeURIComponent(location.hash.slice(1)));
            if (wanted !== undefined && wanted !== page.section) {
                location.replace("index.html?page=" + splitPage(page.file, wanted).id + location.hash);
                return;
            }
            content.replaceChildren(...(doc.sections.get(page.section) || []));
            split = await loadSplitsFor(page.file, await fetchText(page.file));
        } else {
            const md = await fetchText(page.file);
            content.innerHTML = marked.parse(md);
            addHeadingIds(content);
            split = await loadSplitsFor(page.file, md);
        }
    } catch (err) {
        content.textContent = "Could not load " + page.file + " (" + err.message + ")";
        return;
    }

    rewriteLinks(content, page.file, split);
    upgradeCodeBlocks(content);
    addScratchEditors(content);

    if (location.hash) {
        const target = document.getElementById(location.hash.slice(1));
        if (target) target.scrollIntoView();
    }
}

main();
