// The playground page: a full-screen editor wired to the wasm runner, with
// example loading, stage dumps, stdin, and shareable URLs (see SHARING below).

"use strict";

const DEFAULT_PROGRAM = `import core, list, math in

let
\t-- Primality test: n is prime when no divisor exists in [2, sqrt n]
\tdivides = d -> n -> eq 0 (mod n d),
\tisPrime = n -> rangeIncl 2 (floor (sqrt n)) > noneMatch (divides n) > and (gte 2 n),
\tprimes  = upFrom 2 > filter isPrime,    -- lazy infinite stream of primes

\t-- Fibonacci as a self-referential lazy stream
\tfibs = prepend [1;1] (zipWith add fibs (drop 1 fibs))
in

[take 10 primes; take 10 fibs] > map show > eval
`;

// The ceiling on a single run. It is a backstop against a runaway program, not
// a budget: the examples menu ships programs that legitimately run for minutes
// under wasm (sudoku ~90 s, random-chisquare ~200 s measured on an Intel Core
// i7-6700K, and slower hardware in proportion), and the Stop button is always
// available, so the limit is set well above the slowest.
//
// countdown.þ and euler/p004-palindrome-product.þ are marked slow for a
// different reason: under the wasm32 build they run into Go's 4 GiB
// linear-memory ceiling (confirmed independent of GOGC/GOMAXPROCS — the
// native build finishes the same program using well under 1 GB of RSS, so this
// is the wasm target retaining far more garbage than native for the same
// work, not an algorithmic issue) and crash with a raw runtime OOM panic
// rather than a Thunky error. Marking them slow only excludes them from the
// automated wasm run in web/check-examples.mjs; they are still offered (and
// will still crash) in the live playground.
const TIMEOUT_MS = 300000;
const TIMEOUT_LABEL = TIMEOUT_MS >= 60000
    ? TIMEOUT_MS / 60000 + " min"
    : TIMEOUT_MS / 1000 + " s";

const SAMPLE_TEXT = `the quick brown fox jumps over the lazy dog
the quick brown fox is quick and the dog is lazy
a lazy dog sleeps while the quick fox runs
`;

// Every example the site ships, grouped for the picker.
//
//   stdin   a data file to pre-fill the stdin box with, for programs that read
//           their input rather than embedding it
//   modules local modules to fetch and hand to the runtime — the browser has no
//           filesystem, so this stands in for the directory they sit in natively
//   slow    takes tens of seconds natively, and proportionally longer here
const EXAMPLE_GROUPS = [
    {
        label: "Examples",
        items: [
            { file: "examples.þ", name: "A tour of the language" },
            { file: "streams.þ", name: "Infinite lists and self-reference" },
            { file: "wordfreq.þ", name: "Word frequency (reads stdin)", stdinText: SAMPLE_TEXT },
            { file: "dijkstra.þ", name: "Dijkstra shortest paths" },
            { file: "huffman.þ", name: "Huffman coding" },
            { file: "countdown.þ", name: "Countdown numbers game", slow: true },
            { file: "sudoku.þ", name: "Sudoku solver" },
            { file: "pentomino.þ", name: "Pentomino tilings of a 3x20 rectangle" },
            { file: "random-chisquare.þ", name: "Chi-square of a hash stream", slow: true },
            { file: "core_tests.þ", name: "Standard library test suite" },
        ],
    },
    {
        label: "Project Euler",
        items: [
            { file: "euler/p001-multiples.þ", name: "Project Euler 1: Multiples of 3 and 5" },
            { file: "euler/p002-even-fibonacci.þ", name: "Project Euler 2: Even Fibonacci numbers" },
            { file: "euler/p003-largest-prime-factor.þ", name: "Project Euler 3: Largest prime factor" },
            { file: "euler/p004-palindrome-product.þ", name: "Project Euler 4: Largest palindrome product", slow: true },
            { file: "euler/p005-smallest-multiple.þ", name: "Project Euler 5: Smallest multiple" },
            { file: "euler/p006-sum-square-difference.þ", name: "Project Euler 6: Sum square difference" },
            { file: "euler/p007-nth-prime.þ", name: "Project Euler 7: 10001st prime" },
            { file: "euler/p008-largest-product.þ", name: "Project Euler 8: Largest product in a series", stdin: "euler/data/p008-number.txt" },
            { file: "euler/p009-pythagorean-triplet.þ", name: "Project Euler 9: Special Pythagorean triplet" },
            { file: "euler/p011-grid-product.þ", name: "Project Euler 11: Largest product in a grid", stdin: "euler/data/p011-grid.txt" },
            { file: "euler/p012-triangle-divisors.þ", name: "Project Euler 12: Highly divisible triangular number", modules: { euler: "euler/euler.th" } },
            { file: "euler/p013-large-sum.þ", name: "Project Euler 13: Large sum", stdin: "euler/data/p013-numbers.txt" },
            { file: "euler/p014-longest-collatz.þ", name: "Project Euler 14: Longest Collatz sequence", slow: true },
            { file: "euler/p016-power-digit-sum.þ", name: "Project Euler 16: Power digit sum" },
            { file: "euler/p017-number-letters.þ", name: "Project Euler 17: Number letter counts" },
            { file: "euler/p018-maximum-path-sum.þ", name: "Project Euler 18: Maximum path sum I  (and 67, unchanged)", stdin: "euler/data/p018-triangle.txt" },
            { file: "euler/p019-counting-sundays.þ", name: "Project Euler 19: Counting Sundays" },
            { file: "euler/p020-factorial-digit-sum.þ", name: "Project Euler 20: Factorial digit sum" },
            { file: "euler/p021-amicable-numbers.þ", name: "Project Euler 21: Amicable numbers", modules: { euler: "euler/euler.th" } },
            { file: "euler/p022-names-scores.þ", name: "Project Euler 22: Names scores", stdin: "euler/data/p022-names.txt" },
            { file: "euler/p024-lexicographic-permutation.þ", name: "Project Euler 24: Lexicographic permutations" },
            { file: "euler/p025-thousand-digit-fibonacci.þ", name: "Project Euler 25: 1000-digit Fibonacci number" },
            { file: "euler/p029-distinct-powers.þ", name: "Project Euler 29: Distinct powers", slow: true },
            { file: "euler/p030-digit-fifth-powers.þ", name: "Project Euler 30: Digit fifth powers", modules: { euler: "euler/euler.th" }, slow: true },
            { file: "euler/p031-coin-sums.þ", name: "Project Euler 31: Coin sums" },
            { file: "euler/p034-digit-factorials.þ", name: "Project Euler 34: Digit factorials" },
            { file: "euler/p036-double-base-palindromes.þ", name: "Project Euler 36: Double-base palindromes" },
            { file: "euler/p037-truncatable-primes.þ", name: "Project Euler 37: Truncatable primes", modules: { euler: "euler/euler.th" }, slow: true },
            { file: "euler/p040-champernowne.þ", name: "Project Euler 40: Champernowne's constant" },
            { file: "euler/p041-pandigital-prime.þ", name: "Project Euler 41: Pandigital prime", modules: { euler: "euler/euler.th" }, slow: true },
            { file: "euler/p042-coded-triangle-words.þ", name: "Project Euler 42: Coded triangle numbers", stdin: "euler/data/p042-words.txt" },
            { file: "euler/p048-self-powers.þ", name: "Project Euler 48: Self powers" },
            { file: "euler/p052-permuted-multiples.þ", name: "Project Euler 52: Permuted multiples", slow: true },
            { file: "euler/p055-lychrel-numbers.þ", name: "Project Euler 55: Lychrel numbers", slow: true },
            { file: "euler/p057-square-root-convergents.þ", name: "Project Euler 57: Square root convergents", slow: true },
            { file: "euler/p059-xor-decryption.þ", name: "Project Euler 59: XOR decryption", stdin: "euler/data/p059-cipher.txt" },
            { file: "euler/p063-powerful-digit-counts.þ", name: "Project Euler 63: Powerful digit counts" },
            { file: "euler/p018-maximum-path-sum.þ", name: "Project Euler 67: Maximum path sum II — the same program, bigger triangle", stdin: "euler/data/p067-triangle.txt" },
            { file: "euler/p097-large-non-mersenne.þ", name: "Project Euler 97: Large non-Mersenne prime" },
        ],
    },
    {
        label: "Rosetta Code",
        items: [
            { file: "rosetta/100-doors.þ", name: "Rosetta Code: 100 doors" },
            { file: "rosetta/99-bottles.þ", name: "Rosetta Code: 99 bottles of beer" },
            { file: "rosetta/ackermann.þ", name: "Rosetta Code: Ackermann function" },
            { file: "rosetta/binary-search.þ", name: "Rosetta Code: Binary search" },
            { file: "rosetta/binary-tree-traversal.þ", name: "Rosetta Code: Tree traversal" },
            { file: "rosetta/caesar-cipher.þ", name: "Rosetta Code: Caesar cipher" },
            { file: "rosetta/crc-32.þ", name: "Rosetta Code: CRC-32" },
            { file: "rosetta/fizzbuzz.þ", name: "Rosetta Code: FizzBuzz" },
            { file: "rosetta/gray-code.þ", name: "Rosetta Code: Gray code" },
            { file: "rosetta/hailstone.þ", name: "Rosetta Code: Hailstone sequence (Collatz)" },
            { file: "rosetta/happy-numbers.þ", name: "Rosetta Code: Happy numbers" },
            { file: "rosetta/json-load-print.þ", name: "Rosetta Code: JSON" },
            { file: "rosetta/levenshtein-distance.þ", name: "Rosetta Code: Levenshtein distance" },
            { file: "rosetta/lzw-compression.þ", name: "Rosetta Code: LZW compression" },
            { file: "rosetta/man-or-boy-test.þ", name: "Rosetta Code: Man or boy test" },
            { file: "rosetta/mandelbrot.þ", name: "Rosetta Code: Mandelbrot set" },
            { file: "rosetta/matrix-multiplication.þ", name: "Rosetta Code: Matrix multiplication" },
            { file: "rosetta/n-queens.þ", name: "Rosetta Code: N-queens problem" },
            { file: "rosetta/pascals-triangle.þ", name: "Rosetta Code: Pascal's triangle" },
            { file: "rosetta/priority-queue.þ", name: "Rosetta Code: Priority queue" },
            { file: "rosetta/roman-numerals.þ", name: "Rosetta Code: Roman numerals (encode and decode)" },
            { file: "rosetta/rsa-code.þ", name: "Rosetta Code: RSA code" },
            { file: "rosetta/sieve-of-eratosthenes.þ", name: "Rosetta Code: Sieve of Eratosthenes" },
            { file: "rosetta/sorting-algorithms.þ", name: "Rosetta Code: Sorting algorithms" },
            { file: "rosetta/towers-of-hanoi.þ", name: "Rosetta Code: Towers of Hanoi" },
            { file: "rosetta/word-wrap.þ", name: "Rosetta Code: Word wrap" },
            { file: "rosetta/y-combinator.þ", name: "Rosetta Code: Y combinator" },
            { file: "rosetta/zebra-puzzle.þ", name: "Rosetta Code: Zebra puzzle" },
        ],
    },
];

const output = document.getElementById("output");
const runBtn = document.getElementById("run-btn");
const stopBtn = document.getElementById("stop-btn");
const shareBtn = document.getElementById("share-btn");
const dumpSelect = document.getElementById("dump-select");
const exampleSelect = document.getElementById("example-select");
const stdinBox = document.getElementById("stdin");
const status = document.getElementById("status");

// Local modules for the loaded example, passed to the runtime on every run.
// Declared up here, above the sharing code, because a shared link restores it
// during module evaluation: an async function body runs synchronously until its
// first await, so applyPayload can reach this before the module finishes
// evaluating. Declared further down, that was a temporal-dead-zone
// ReferenceError which the bootstrap caught and reported as a corrupt link.
let currentModules = {};

// --- SHARING ---------------------------------------------------------------
//
// The fragment carries the whole state of a run, not just the program. It used
// to carry only the program, which broke every shared example that reads stdin
// or imports a local module: the recipient got a program with nothing to read
// and no `euler` module to resolve, so it failed for them and worked for the
// sender.
//
//   #p=<base64url>   the payload below, JSON, deflate-raw compressed
//   #u=<base64url>   the same JSON uncompressed, where CompressionStream is
//                    missing (Safari before 16.4, Firefox before 113)
//   #code=<base64>   the original format: the program alone, plain base64.
//                    Still read, so links already shared keep working; never
//                    written any more.
//
// Payload keys are single letters, and empty ones are omitted, because the
// uncompressed form has no other way to stay small: c program, i stdin,
// d dump stage, m modules as { name: source }.
//
// base64url rather than base64: '+' and '/' survive a fragment but not every
// chat client, mail client and issue tracker that will carry one of these.

// Past this many characters a URL stops surviving the round trip through the
// tools people paste into. Chrome's own limit is about 32k, but Slack, mail
// clients and issue trackers truncate far earlier, and a truncated link fails
// silently at the far end. Refuse to make one instead.
const MAX_URL_LENGTH = 12000;

function bytesToBase64url(bytes) {
    let binary = "";
    for (let i = 0; i < bytes.length; i += 0x8000) {
        binary += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    }
    return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function base64urlToBytes(text) {
    let b64 = text.replace(/-/g, "+").replace(/_/g, "/");
    while (b64.length % 4) b64 += "=";
    const binary = atob(b64);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    return bytes;
}

const canCompress = typeof CompressionStream === "function"
    && typeof DecompressionStream === "function";

async function pipeThrough(bytes, transform) {
    const stream = new Blob([bytes]).stream().pipeThrough(transform);
    return new Uint8Array(await new Response(stream).arrayBuffer());
}

// The state worth carrying, minus anything empty.
function currentPayload() {
    const payload = { c: editor.getValue() };
    if (stdinBox.value) payload.i = stdinBox.value;
    if (dumpSelect.value) payload.d = dumpSelect.value;
    if (Object.keys(currentModules).length) payload.m = currentModules;
    return payload;
}

function applyPayload(payload) {
    editor.setValue(payload.c || "");
    stdinBox.value = payload.i || "";
    dumpSelect.value = payload.d || "";
    currentModules = payload.m || {};
    // Open the stdin drawer when there is input to see, so the recipient of a
    // link knows the program is being fed something.
    if (payload.i) document.querySelector(".pg-stdin").open = true;
}

// What, if anything, the fragment asks us to load. Returns null for no
// fragment; { code } for one that can be decoded synchronously (so the editor
// can be built with the right text and never flash the default program); or
// { deferred: encoded } for the compressed form, which cannot.
function parseFragment() {
    const hash = location.hash;
    let match;
    if ((match = hash.match(/^#p=(.*)$/))) return { deferred: match[1] };
    if ((match = hash.match(/^#u=(.*)$/))) {
        return { payload: decodeUncompressed(match[1]) };
    }
    if ((match = hash.match(/^#code=(.*)$/))) {
        try {
            return { payload: { c: decodeURIComponent(escape(atob(match[1]))) } };
        } catch (err) {
            return { error: "the #code= payload is not valid base64" };
        }
    }
    return null;
}

function decodeUncompressed(encoded) {
    return JSON.parse(new TextDecoder().decode(base64urlToBytes(encoded)));
}

const fragment = (() => {
    try {
        return parseFragment();
    } catch (err) {
        return { error: err.message };
    }
})();

// Thunky sources are indented with tabs, shown four columns wide.
const editor = CodeMirror(document.getElementById("editor"), {
    value: fragment
        ? (fragment.payload ? fragment.payload.c || "" : "")
        : DEFAULT_PROGRAM,
    mode: "thunky",
    theme: "thunky",
    lineNumbers: true,
    lineWrapping: true,
    indentUnit: 4,
    tabSize: 4,
    indentWithTabs: true,
    extraKeys: {
        "Ctrl-Enter": run,
        "Cmd-Enter": run,
        Tab: cm => cm.execCommand(cm.somethingSelected() ? "indentMore" : "insertTab"),
        "Shift-Tab": cm => cm.execCommand("indentLess"),
        // Tab indents, so it cannot also move focus. Esc is the way out
        // (WCAG 2.1.2: no keyboard trap).
        Esc: cm => cm.getInputField().blur(),
    },
});
editor.getWrapperElement().setAttribute("aria-label",
    "Thunky program editor. Press Escape to leave the editor.");

// Finish loading a shared link. A corrupt or truncated payload used to be
// discarded in silence, leaving the recipient looking at the default program
// and no reason to think anything had gone wrong; now it says so.
(async () => {
    if (!fragment) return;
    try {
        if (fragment.error) throw new Error(fragment.error);
        if (fragment.deferred) {
            if (!canCompress) {
                throw new Error("this browser cannot decompress the link " +
                    "(it has no DecompressionStream)");
            }
            const bytes = await pipeThrough(base64urlToBytes(fragment.deferred),
                new DecompressionStream("deflate-raw"));
            applyPayload(JSON.parse(new TextDecoder().decode(bytes)));
        } else {
            applyPayload(fragment.payload);
        }
    } catch (err) {
        editor.setValue(DEFAULT_PROGRAM);
        output.textContent = "This shared link could not be read: " +
            err.message + ".\nIt may have been truncated in transit — the " +
            "whole URL, fragment included, has to arrive intact.";
        status.textContent = "bad link";
        status.className = "pg-status failed";
    }
})();

// Options are keyed by index rather than by filename, because one program can
// appear twice with different input — Euler 18 and 67 are the same file.
const examplesByKey = new Map();
for (const group of EXAMPLE_GROUPS) {
    const optgroup = document.createElement("optgroup");
    optgroup.label = group.label;
    for (const item of group.items) {
        const key = String(examplesByKey.size);
        examplesByKey.set(key, item);
        const opt = document.createElement("option");
        opt.value = key;
        opt.textContent = item.name + (item.slow ? "  ·  slow" : "");
        optgroup.appendChild(opt);
    }
    exampleSelect.appendChild(optgroup);
}

async function fetchExampleFile(path) {
    const resp = await fetch("examples/" + path);
    if (!resp.ok) throw new Error(path + " (" + resp.status + ")");
    return await resp.text();
}

exampleSelect.addEventListener("change", async () => {
    const item = examplesByKey.get(exampleSelect.value);
    exampleSelect.value = "";
    if (!item) return;
    try {
        editor.setValue(await fetchExampleFile(item.file));
        stdinBox.value = item.stdin
            ? await fetchExampleFile(item.stdin)
            : (item.stdinText || "");
        const modules = {};
        for (const [name, path] of Object.entries(item.modules || {})) {
            modules[name] = await fetchExampleFile(path);
        }
        currentModules = modules;
        // The fragment describes whatever was in the editor a moment ago, not
        // this example. Drop it rather than leave the URL lying.
        if (location.hash) history.replaceState(null, "", location.pathname);
    } catch (err) {
        output.textContent = "Could not load example: " + err.message;
    }
});

function formatElapsed(ms) {
    if (ms < 1000) return Math.round(ms) + " ms";
    return (ms / 1000).toFixed(2) + " s";
}

async function run() {
    runBtn.disabled = true;
    stopBtn.disabled = false;
    output.textContent = "";
    status.textContent = "running…";
    status.className = "pg-status running";

    let got = "";
    const result = await ThunkyRunner.run(editor.getValue(), {
        stdin: stdinBox.value,
        dump: dumpSelect.value,
        modules: currentModules,
        timeoutMs: TIMEOUT_MS,
        onOutput: text => { got += text; output.textContent = got; },
    });

    runBtn.disabled = false;
    stopBtn.disabled = true;
    if (result.cancelled) {
        status.textContent = "stopped";
        status.className = "pg-status failed";
        return;
    }

    // The compiler and runtime print their own located diagnostics, which the
    // worker forwards to `got`; the status line only summarises the outcome.
    const elapsed = formatElapsed(result.elapsedMs);
    if (result.timedOut) {
        output.textContent = got + (got ? "\n" : "") + "[stopped: exceeded the " + TIMEOUT_LABEL + " time limit]";
        status.textContent = "timed out after " + elapsed;
        status.className = "pg-status failed";
    } else if (result.hostError) {
        output.textContent = got + (got ? "\n" : "") + "[could not run: " + result.hostError + "]";
        status.textContent = "host error";
        status.className = "pg-status failed";
    } else if (result.exitCode) {
        if (got === "") output.textContent = "[exited with status " + result.exitCode + "]";
        status.textContent = "failed (status " + result.exitCode + ") in " + elapsed;
        status.className = "pg-status failed";
    } else {
        if (got === "") output.textContent = "(no output — use show, peek or write to print)";
        status.textContent = "finished in " + elapsed;
        status.className = "pg-status ok";
    }
}

runBtn.addEventListener("click", run);
stopBtn.addEventListener("click", () => ThunkyRunner.stop());

shareBtn.addEventListener("click", async () => {
    const json = new TextEncoder().encode(JSON.stringify(currentPayload()));
    const hash = canCompress
        ? "#p=" + bytesToBase64url(await pipeThrough(json, new CompressionStream("deflate-raw")))
        : "#u=" + bytesToBase64url(json);
    const url = location.origin + location.pathname + hash;

    if (url.length > MAX_URL_LENGTH) {
        const kb = n => Math.ceil(n / 1024) + " KB";
        output.textContent = "This program is too large to put in a link (" +
            kb(url.length) + "; the limit is " + kb(MAX_URL_LENGTH) + ").\n" +
            (stdinBox.value.length > editor.getValue().length
                ? "Most of it is the standard input — clear the stdin box, or " +
                  "point the recipient at the example that supplies it."
                : "Shorten the program, or share it as a file.");
        status.textContent = "too large to share";
        status.className = "pg-status failed";
        return;
    }

    history.replaceState(null, "", hash);
    try {
        await navigator.clipboard.writeText(url);
        shareBtn.textContent = "Copied!";
    } catch (err) {
        shareBtn.textContent = "URL updated";
    }
    setTimeout(() => { shareBtn.textContent = "Share"; }, 1500);
});
