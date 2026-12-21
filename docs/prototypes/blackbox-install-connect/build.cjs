// Generates index.html (spec v1.1): the REAL Place a Blackbox dialog look, built from the app's own CSS.
// Run: node docs/prototypes/blackbox-install-connect/build.cjs   (reads web/src, writes index.html next to this file)
const fs = require('fs');
const path = require('path');
const root = path.resolve(__dirname, '../../..');
const src = (p) => fs.readFileSync(path.join(root, 'web/src', p), 'utf8');
const style = (p) => { const s = src(p); const a = s.indexOf('<style>'); const b = s.indexOf('</style>'); return s.slice(a + 7, b); };
const noGlobal = (css) => css.split('\n').filter((l) => !l.includes(':global(')).join('\n');

// Real tokens with the real fonts inlined (so the file stands alone).
let tokens = src('brand/tokens.css');
tokens = tokens.replace(/url\("\.\.\/fonts\/([^"]+)"\)/g, (m, f) => 'url("data:font/woff2;base64,' + fs.readFileSync(path.join(root, 'web/src/fonts', f)).toString('base64') + '")');
const appCss = src('app.css');
const rail = '.rp{' + style('components/blackboxWizard/ProgressRail.svelte') + '}';
const radio = '.rc{' + style('components/blackboxWizard/RadioCards.svelte') + '}';
const seg = '.sc{' + style('components/blackboxWizard/SegmentedControl.svelte') + '}';
const dlg = noGlobal(style('components/blackboxWizard/WizardDialog.svelte'));
const wiz = noGlobal(style('components/BlackboxPlaceWizard.svelte'));
const nameCss = style('components/blackboxWizard/StepName.svelte');

const extra = `
html,body{min-width:1100px}
.proto{background:#f3c74d;color:#1d1700;padding:8px 16px;display:flex;gap:6px 18px;align-items:center;font-size:13px;flex-wrap:wrap;position:relative;z-index:100}
.proto button{background:transparent;border:1px solid #1d1700;padding:4px 10px;font-size:13px;color:#1d1700;border-radius:0}
.proto button[aria-pressed=true]{background:#1d1700;color:#f3c74d}
.shellbar{height:52px;display:flex;align-items:center;gap:24px;padding:0 24px;border-bottom:1px solid var(--line);background:var(--surface);color:var(--text-2)}
.shellbar b{color:var(--text)}
.stage{min-height:calc(100vh - 100px);background:var(--bg);position:relative}
.scrim{position:fixed;inset:44px 0 0 0;background:var(--scrim);z-index:40}
.dlgwrap{position:fixed;inset:44px 0 0 0;z-index:50;display:grid;place-items:center}
.pop{position:relative;font-size:14px;width:min(680px,calc(100vw - 32px));max-height:calc(100vh - 100px);overflow:hidden;color:var(--text);background:var(--surface);border:1px solid var(--hairline);border-radius:var(--radius-md);box-shadow:var(--shadow-pop)}
.pop .shell{max-height:calc(100vh - 102px)}
.pop.fixed .shell{height:min(700px,calc(100vh - 102px))}
.field{display:grid;gap:var(--space-2);min-width:0}
.field>label,.lbl{color:var(--text);font-size:var(--fs-4);font-weight:500}
.inp{box-sizing:border-box;width:100%;min-height:44px;padding:0 var(--space-3);color:var(--text);font:inherit;background:var(--surface);border:1px solid var(--control-line);border-radius:var(--radius-sm)}
.inp:focus{border-color:var(--accent);outline:none;box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 12%,transparent)}
.inp[aria-invalid=true]{border-color:var(--bad)}
textarea.inp{padding:var(--space-3);min-height:88px;font-family:var(--mono);font-size:var(--fs-3)}
.hint{margin:0;color:var(--text-2);font-size:var(--fs-3)}
.two{display:grid;grid-template-columns:1fr 1fr;gap:var(--space-4)}
.sect{display:grid;gap:var(--space-3)}
.sect>h3{margin:0;font-size:var(--fs-5);font-weight:600}
.box{display:grid;gap:var(--space-2);padding:var(--space-3);border:1px solid var(--line);border-radius:var(--radius-sm);background:var(--surface-2);font-size:var(--fs-3)}
.box.warn{border-color:var(--warn);border-left-width:3px}
.box.bad{border-color:var(--bad);border-left-width:3px}
.box.ok{border-color:var(--tone-ok);border-left-width:3px}
.box .ig{color:var(--warn)}.box .no{color:var(--bad)}
.inline-error{margin:0;color:var(--bad);font-size:var(--fs-3)}
.inline-warn{margin:0;color:var(--warn);font-size:var(--fs-3)}
.chk{display:flex;gap:var(--space-3);align-items:flex-start;min-height:36px;font-size:var(--fs-4)}
.chk input{width:18px;height:18px;margin:2px 0 0;accent-color:var(--accent)}
.sc .segments{display:inline-flex}
.actions{display:flex;gap:var(--space-3);align-items:center;flex-wrap:wrap}
.card2{display:grid;gap:var(--space-2);padding:var(--space-4);border:1px solid var(--line);border-radius:var(--radius-sm);background:var(--surface)}
.card2 h3{margin:0;font-size:var(--fs-4);font-weight:600}
.card2 .row{display:flex;justify-content:space-between;gap:var(--space-3);align-items:flex-start}
.hide{display:none!important}
.pop details.conn>summary{display:flex;align-items:center;gap:var(--space-3);flex-wrap:wrap;font-weight:600}
.sumstat{font-weight:400;color:var(--text-2);font-size:var(--fs-3)}.sumstat[data-k=ok]{color:var(--accent)}.sumstat[data-k=bad]{color:var(--warn)}
.pop .inner .secondary-button{border:1px solid var(--control-line)}.pop details[open]>summary::before{transform:rotate(45deg)}.pop details:not([open])>summary::before{transform:rotate(-45deg)}.pop .box .quiet-button{padding:0 4px;min-height:0}.pop .sr,.pop legend.sr{overflow:visible!important}.pop .box,.pop .box *,.pop .hint,.pop .inline-warn{overflow-wrap:anywhere;min-width:0}.pop .shell-body{overflow-x:hidden}html,body{min-width:0!important}.two{align-items:start}.inp:focus-visible{outline:2px solid var(--focus);outline-offset:2px}.pop details.conn{padding:0}.pop details.conn>summary{padding:var(--space-2) var(--space-3);min-height:36px}.pop details.conn>.inner{padding:0 var(--space-3) var(--space-3);margin-top:0}.pop .sc label,.pop .chk{min-height:32px}.box [aria-hidden=true]{display:inline-block;margin-right:6px;font-weight:700}.conns{display:grid;gap:var(--space-2)}.pop details.conn[open]{border-color:var(--control-line)}
@media (max-height:800px){.pop .shell-head{padding-top:var(--space-3);padding-bottom:var(--space-3)}.pop .shell-rail{padding-top:var(--space-3)}.pop .shell-body{padding-top:var(--space-4);padding-bottom:var(--space-4);gap:var(--space-4)}}
.gloss{margin:0;color:var(--text-2);font-size:var(--fs-3);line-height:1.4;font-weight:400}.gloss2{margin:0;color:var(--text);font-size:var(--fs-4)}
.rv{border:1px solid var(--line);border-radius:var(--radius-sm);padding:var(--space-4) var(--space-4)}
.rv:first-of-type{margin-top:var(--space-4)}.rvh{display:flex;justify-content:space-between;align-items:center;margin-bottom:var(--space-2)}.rv+.rv{margin-top:-5px}.rvh h3{margin:0;font-size:var(--fs-4);font-weight:600}
.rv dl{display:grid;grid-template-columns:116px 1fr;gap:var(--space-1) var(--space-4);margin:0;font-size:var(--fs-3)}.rv dt{color:var(--text-2)}.rv dd{margin:0;overflow-wrap:anywhere}
.rv .quiet-button{color:var(--text);min-height:24px}
.sp fieldset{min-width:0;margin:0;padding:0;border:0;display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:var(--space-2)}
.sp .option{display:grid;gap:2px;align-content:start;min-height:48px;padding:var(--space-2) var(--space-3);border:1px solid var(--line);border-radius:var(--radius-sm);background:var(--surface);cursor:pointer}
.sp .option:has(input:checked){border-color:var(--accent);background:var(--surface-2)}
.sp .top{display:flex;align-items:center;gap:var(--space-2)}.sp .top input{width:18px;height:18px;margin:0;accent-color:var(--accent)}
.sp small{color:var(--text-2);font-size:var(--fs-3);line-height:1.4}
.gloss2{display:block;color:var(--text-2)!important;font-size:var(--fs-3)!important}.gloss2::before{content:'';display:block;margin:0 0 var(--space-2);width:8px;height:8px;border-radius:50%;background:var(--accent)}
.sc legend.sr{position:absolute;width:1px;height:1px;margin:-1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
.pop details{border:1px solid var(--line);border-radius:var(--radius-sm);padding:var(--space-2) var(--space-3)}
.pop details>.inner{display:grid;gap:var(--space-4);margin-top:var(--space-3)}
.stub{padding:var(--space-6);border:1px dashed var(--control-line);border-radius:var(--radius-sm);color:var(--text-2)}
`;

const body = fs.readFileSync(path.join(__dirname, 'body.html'), 'utf8');
const js = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const html = `<!doctype html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>PROTOTYPE spec v1.1: Place a Blackbox, SQL Server and MongoDB connection (BL-AUD-009)</title>
<!-- GENERATED by build.cjs from the real app CSS (web/src/brand/tokens.css, app.css, WizardDialog, ProgressRail, RadioCards, SegmentedControl, BlackboxPlaceWizard styles). Do not edit by hand; edit body.html or app.js and rebuild.
     Same dialog, same rail, same footer as the app at rc.98. Sample results are chosen with the yellow bar; no live recorder, no real address, user or password. -->
<style>
${tokens}
${appCss}
${rail}
${radio}
${seg}
${dlg}
${wiz}
${extra}
</style>
</head>
<body>
${body}
<script>
${js}
</script>
</body>
</html>
`;
fs.writeFileSync(path.join(__dirname, 'index.html'), html);
console.log('index.html', html.length);
