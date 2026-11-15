// Browser oracle: compare our injected function with actual Tab/Shift+Tab.
// Set PLAYWRIGHT_MODULE and CHROMIUM_EXECUTABLE when using local installations.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const source = fs.readFileSync(path.join(__dirname, "../internal/services/webfocus.js"), "utf8");
const cases = [
  {
    name: "tabindex and hidden/disabled/inert",
    html: '<button id="zero">zero</button><button id="three" tabindex="3">three</button><input id="one" tabindex="1"><input hidden><fieldset disabled><input></fieldset><div inert><button>inert</button></div><button style="visibility:hidden">hidden</button><button id="last">last</button>',
  },
  {
    name: "fieldset legend exception",
    html: '<fieldset disabled><legend><button id="legend">legend</button></legend><input id="disabled"></fieldset><button id="last">last</button>',
  },
  {
    name: "radio group checked",
    html: '<input id="r1" name="g" type="radio"><input id="r2" name="g" type="radio" checked><input id="r3" name="g" type="radio">',
  },
  {
    name: "radio group unchecked",
    html: '<input id="r1" name="g" type="radio"><input id="r2" name="g" type="radio"><input id="r3" name="g" type="radio">',
  },
  {
    name: "contenteditable and summary",
    html: '<div id="edit" contenteditable>edit <span>child</span></div><details><summary id="summary">summary</summary><input id="closed"></details>',
  },
  {
    name: "nested editable and explicit exclusion",
    html: '<div id="edit" contenteditable><div id="nested" contenteditable>nested</div><div id="explicit" contenteditable tabindex="0">explicit</div></div><div contenteditable tabindex="-1">excluded</div>',
  },
  {
    name: "editable child button",
    html: '<div id="edit" contenteditable><button id="button">button</button></div>',
  },
  {
    name: "noneditable child button",
    html: '<div id="edit" contenteditable><button id="button" contenteditable="false">button</button></div>',
  },
  {
    name: "editable child span",
    html: '<div id="edit" contenteditable><span id="span" tabindex="0">span</span></div>',
  },
  {
    name: "nested editable with positive tabindex",
    html: '<div id="edit" contenteditable><div id="positive" contenteditable tabindex="2">positive</div></div><button id="button" tabindex="1">button</button>',
  },
  {
    name: "focus handler redirect",
    html: '<button id="first">first</button><button id="last">last</button><input id="redirect" tabindex="-1">',
    setup: () => {
      for (const id of ["first", "last"])
        document
          .getElementById(id)
          .addEventListener("focus", () => document.getElementById("redirect").focus());
    },
  },
  {
    name: "hidden checked radio",
    html: '<input id="hidden" name="g" type="radio" checked hidden><input id="visible" name="g" type="radio">',
  },
  {
    name: "radio forms independent",
    html: '<form><input id="a" name="g" type="radio" checked></form><form><input id="b" name="g" type="radio" checked></form>',
  },
  {
    name: "display contents shadow host",
    html: '<div id="host" style="display:contents"></div>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<button id="first">first</button><button id="last">last</button>';
    },
  },
  {
    name: "slot fallback content",
    html: '<div id="host"></div>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<slot><button id="fallback">fallback</button></slot>';
    },
  },
  {
    name: "open shadow and slot",
    html: '<div id="host"><button id="slotted" slot="content">slotted</button><button id="not-composed">unassigned</button></div>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<button id="first">first</button><slot name="content"></slot><button id="last">last</button>';
    },
  },
  {
    name: "shadow positive tabindex scope",
    html: '<div id="host" tabindex="3"></div><button id="outside" tabindex="1">outside</button>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<button id="inner" tabindex="1">inner</button>';
    },
  },
  {
    name: "negative shadow host excludes scope",
    html: '<button id="outside">outside</button><div id="host" tabindex="-1"></div>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<button id="excluded">excluded</button>';
    },
  },
  {
    name: "delegates focus",
    html: '<div id="host" tabindex="0"></div>',
    setup: () => {
      document
        .querySelector("#host")
        .attachShadow({ mode: "open", delegatesFocus: true }).innerHTML =
        '<button id="first">first</button><button id="last">last</button>';
    },
  },
  {
    name: "same origin iframe",
    html: '<iframe id="nested" srcdoc="<button id=first>first</button><button id=last>last</button>"></iframe>',
  },
  {
    name: "negative iframe excludes scope",
    html: '<button id="outside">outside</button><iframe id="nested" tabindex="-1" srcdoc="<button id=excluded>excluded</button>"></iframe>',
  },
  {
    name: "nested shadow and iframe",
    html: '<div id="host"></div>',
    setup: () => {
      document.querySelector("#host").attachShadow({ mode: "open" }).innerHTML =
        '<iframe id="nested" srcdoc="<button id=first>first</button><button id=last>last</button>"></iframe>';
    },
  },
];
const activePath = () => {
  const result = [];
  let root = document;
  for (;;) {
    const el = root.activeElement;
    if (!el) break;
    result.push(el.id || el.localName);
    if (el.shadowRoot?.activeElement) root = el.shadowRoot;
    else if (el.localName === "iframe" && el.contentDocument) root = el.contentDocument;
    else break;
  }
  return result;
};
(async () => {
  const browser = await chromium.launch({
    headless: true,
    executablePath: process.env.CHROMIUM_EXECUTABLE,
  });
  const page = await browser.newPage();
  const results = [];
  const failures = [];
  try {
    for (const test of cases) {
      const prepare = async (back) => {
        await page.setContent(
          '<button id="before">before</button><iframe id="subject"></iframe><button id="after">after</button>',
        );
        const frame = await (await page.$("#subject")).contentFrame();
        await frame.setContent(test.html);
        if (test.setup) await frame.evaluate(test.setup);
        // Wait for nested frame load without a timing sleep.
        await frame.evaluate(async () => {
          const roots = [document];
          for (let i = 0; i < roots.length; i++)
            for (const el of roots[i].querySelectorAll("*")) {
              if (el.shadowRoot) roots.push(el.shadowRoot);
              if (el.localName === "iframe" && el.contentDocument?.readyState !== "complete") {
                await new Promise((resolve) =>
                  el.addEventListener("load", resolve, { once: true }),
                );
              }
            }
        });
        await page.locator(back ? "#after" : "#before").focus();
        return frame;
      };
      for (const back of [false, true]) {
        await prepare(back);
        await page.keyboard.press(back ? "Shift+Tab" : "Tab");
        const expected = await page.evaluate(activePath);
        // Use a fresh document for each path: native radio-group navigation
        // remembers the last focused member even when no radio is checked.
        const frame = await prepare(back);
        const focused = await frame.evaluate(source + "(" + back + ")");
        const actual = await page.evaluate(activePath);
        try {
          assert.equal(focused, true, `${test.name} back=${back} did not focus`);
          assert.deepEqual(actual, expected, `${test.name} back=${back}`);
        } catch (error) {
          failures.push(String(error));
        }
        results.push({ case: test.name, back, active: actual });
      }
    }
    console.log(
      JSON.stringify({ browser: await browser.version(), cases: results, failures }, null, 2),
    );
    assert.equal(failures.length, 0, failures.join("\n"));
  } finally {
    await browser.close();
  }
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
