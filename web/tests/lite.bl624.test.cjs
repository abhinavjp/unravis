const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// BL-624: the Unravis Lite page says what is kept, explains its fact labels, and the Charts page shows when it read.
const app = fs.readFileSync(path.resolve(__dirname, '..', 'lite', 'App.svelte'), 'utf8').replace(/\r\n/g, '\n');

test('BL-624: the storage note names what the browser stores', () => {
  assert.doesNotMatch(app, /keeps nothing on this computer/);
  assert.match(app, /Your browser stores your chart and theme choices; unless you start Unravis Lite with a fixed --port, they are not remembered/);
});

test('BL-624: Recorder, Samples every, Files and Blackbox service are explained on the page', () => {
  for (const label of ['Recorder', 'Samples every', 'Files']) {
    assert.match(app, new RegExp('<dt>' + label + '</dt><dd>.*<span class="explain">'), label);
  }
  assert.match(app, /the Blackbox service, the Windows service that runs it\./);
});

test('BL-624: the Charts page has a read time and a Refresh that draws the charts again', () => {
  const charts = app.slice(app.indexOf('onclick={refreshCharts}'), app.indexOf('</main>'));
  assert.match(charts, /'Read at ' \+ readAt/);
  assert.match(charts, /\{#key chartReads\}<BlackboxCharts \{item\} inline \/>\{\/key\}/);
});
