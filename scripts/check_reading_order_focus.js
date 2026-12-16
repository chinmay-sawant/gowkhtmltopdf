#!/usr/bin/env node
// check_reading_order_focus.js [input.html]
//
// Opens testdata/properties/html/prop-039.html in headless Chrome and sends
// real Tab key events. Asserts the keyboard focus order for:
//   row 483 reading-flow: flex-flow   -> 1, 2, 3 (visual left-to-right is 3, 2, 1)
//   row 484 reading-order: 1 on B     -> A, C, B
// The puppeteer-core module lives in scripts/puppeteer/node_modules
// (npm ci --prefix scripts/puppeteer). Chrome defaults to /usr/bin/google-chrome;
// override with PUPPETEER_EXECUTABLE_PATH.
'use strict';

const { resolve } = require('path');
const { pathToFileURL } = require('url');

const puppeteer = require(resolve(__dirname, 'puppeteer', 'node_modules', 'puppeteer-core'));

const DEFAULT_HTML = resolve(__dirname, '..', 'testdata', 'properties', 'html', 'prop-039.html');

async function readRow(page, idx) {
  return page.evaluate((rowIdx) => {
    const cells = [...document.querySelectorAll('table.audit td.idx')];
    const idxCell = cells.find((cell) => cell.textContent.trim() === rowIdx);
    const tr = idxCell && idxCell.closest('tr');
    const demo = tr && tr.querySelector('.focus-demo');
    if (!demo) {
      return null;
    }
    const spans = [...demo.querySelectorAll('span[tabindex="0"]')];
    const items = spans.map((span) => {
      const rect = span.getBoundingClientRect();
      return {
        text: span.textContent.trim(),
        left: rect.left,
        top: rect.top,
        readingOrder: getComputedStyle(span).readingOrder,
      };
    });
    const visual = [...items].sort((a, b) => (a.left - b.left) || (a.top - b.top)).map((item) => item.text);
    return {
      flexDirection: getComputedStyle(demo).flexDirection,
      readingFlow: getComputedStyle(demo).readingFlow,
      visual,
      items,
    };
  }, idx);
}

async function main() {
  const htmlPath = process.argv[2] ? resolve(process.argv[2]) : DEFAULT_HTML;
  const executablePath = process.env.PUPPETEER_EXECUTABLE_PATH || '/usr/bin/google-chrome';

  const browser = await puppeteer.launch({
    executablePath,
    headless: true,
    args: [
      '--no-sandbox',
      '--disable-setuid-sandbox',
      '--disable-dev-shm-usage',
      '--disable-gpu',
    ],
  });

  try {
    const browserVersion = await browser.version();
    const page = await browser.newPage();
    await page.goto(pathToFileURL(htmlPath).href, { waitUntil: 'load' });

    const support = await page.evaluate(() => ({
      readingFlowFlexFlow: CSS.supports('reading-flow', 'flex-flow'),
      readingOrderOne: CSS.supports('reading-order', '1'),
    }));

    const row483 = await readRow(page, '483');
    const row484 = await readRow(page, '484');

    await page.bringToFront();
    const initialTag = await page.evaluate(() => {
      if (document.activeElement && document.activeElement !== document.body) {
        document.activeElement.blur();
      }
      return document.activeElement ? document.activeElement.tagName : 'NONE';
    });

    const expected = [
      { row: '483', text: '1' },
      { row: '483', text: '2' },
      { row: '483', text: '3' },
      { row: '484', text: 'A' },
      { row: '484', text: 'C' },
      { row: '484', text: 'B' },
    ];

    const observed = [];
    for (let i = 0; i < expected.length; i++) {
      await page.keyboard.press('Tab');
      observed.push(await page.evaluate(() => {
        const el = document.activeElement;
        if (!el) {
          return { tag: 'NONE', text: '', row: null, inFocusDemo: false };
        }
        const cell = el.closest && el.closest('tr');
        const idxCell = cell && cell.querySelector('td.idx');
        return {
          tag: el.tagName,
          text: (el.textContent || '').trim(),
          row: idxCell ? idxCell.textContent.trim() : null,
          inFocusDemo: !!(el.closest && el.closest('.focus-demo')),
        };
      }));
    }

    const got483 = observed.filter((item) => item.row === '483').map((item) => item.text);
    const got484 = observed.filter((item) => item.row === '484').map((item) => item.text);

    console.log(`browser: ${browserVersion}`);
    console.log(`CSS.supports reading-flow:flex-flow = ${support.readingFlowFlexFlow}`);
    console.log(`CSS.supports reading-order:1 = ${support.readingOrderOne}`);
    console.log(`initial focus before Tab: ${initialTag}`);
    console.log(`row 483 computed: flex-direction=${row483 && row483.flexDirection}, reading-flow=${row483 && row483.readingFlow}`);
    console.log(`row 483 visual left-to-right: ${row483 ? row483.visual.join(', ') : '(missing)'}`);
    console.log(`row 483 Tab order: ${got483.join(', ') || '(none)'} (expected 1, 2, 3)`);
    console.log(`row 484 computed: reading-flow=${row484 && row484.readingFlow}, B reading-order=${row484 && row484.items[1] && row484.items[1].readingOrder}`);
    console.log(`row 484 visual left-to-right: ${row484 ? row484.visual.join(', ') : '(missing)'}`);
    console.log(`row 484 Tab order: ${got484.join(', ') || '(none)'} (expected A, C, B)`);
    console.log(`combined Tab sequence: ${observed.map((item) => `${item.text}@${item.row || item.tag}`).join(' -> ')}`);

    const failures = [];
    if (!support.readingFlowFlexFlow) {
      failures.push('browser reports reading-flow: flex-flow unsupported');
    }
    if (!support.readingOrderOne) {
      failures.push('browser reports reading-order: 1 unsupported');
    }
    if (!row483 || !row484) {
      failures.push('prop-039 focus-demo rows 483/484 not found');
    } else {
      if (row483.flexDirection !== 'row-reverse') {
        failures.push(`row 483 flex-direction = ${row483.flexDirection}, want row-reverse`);
      }
      if (row483.readingFlow !== 'flex-flow') {
        failures.push(`row 483 reading-flow = ${row483.readingFlow}, want flex-flow`);
      }
      if (row483.visual.join(',') !== '3,2,1') {
        failures.push(`row 483 visual order = ${row483.visual.join(',')}, want 3,2,1`);
      }
      if (row484.readingFlow !== 'source-order') {
        failures.push(`row 484 reading-flow = ${row484.readingFlow}, want source-order`);
      }
      if (row484.visual.join(',') !== 'A,B,C') {
        failures.push(`row 484 visual order = ${row484.visual.join(',')}, want A,B,C`);
      }
    }
    for (let i = 0; i < expected.length; i++) {
      const want = expected[i];
      const got = observed[i];
      if (!got || !got.inFocusDemo || got.row !== want.row || got.text !== want.text) {
        failures.push(`Tab ${i + 1}: got ${got ? `${got.text || got.tag}@${got.row || got.tag}` : 'nothing'}, want ${want.text}@${want.row}`);
      }
    }

    if (failures.length > 0) {
      console.error('FAIL:');
      for (const failure of failures) {
        console.error(`  - ${failure}`);
      }
      process.exitCode = 1;
      return;
    }

    console.log('PASS: prop-039 Tab focus order is 1,2,3 (row 483) and A,C,B (row 484)');
  } finally {
    await browser.close();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
