/* ---- Real registry sentences (internal/blackbox/doctor.go, doctorReasonRegistry, commit on master 11 Dec 2026) ---- */
const SVC = 'UnravisBlackbox', SQLSVC = 'UnravisBlackboxSql';
const SQL_GRANT = `-- Run in SSMS as an admin. The Blackbox never runs this for you.
-- Safe to run again: the login is only created when it is missing, and a repeat GRANT changes nothing.
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\\UnravisBlackboxSql')
    CREATE LOGIN [NT SERVICE\\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;
GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\\UnravisBlackboxSql];
-- SQL Server 2019 and older: use VIEW SERVER STATE instead.
GRANT VIEW ANY DATABASE TO [NT SERVICE\\UnravisBlackboxSql];`;
const A = 'Run as administrator: ';
const REG = {
  'elevation.not-elevated': { say: 'Not running as administrator, so admin-only checks were skipped.', fix: ['Run this command from an elevated (Run as administrator) prompt'] },
  'host-service.not-installed': { say: 'The UnravisBlackbox service is not installed.', fix: [A + 'unravis-blackbox install'] },
  'host-service.stopped': { say: 'The UnravisBlackbox service is installed but stopped.', fix: [A + 'unravis-blackbox start'] },
  'host-service.start-disabled': { say: 'The UnravisBlackbox service is disabled and will not start automatically.', fix: [A + 'sc.exe config ' + SVC + ' start= auto', A + 'unravis-blackbox start'] },
  'recording.no-samples': { say: 'The recording folder has no samples yet.', fix: [A + 'unravis-blackbox start'] },
  'recording.late': { say: 'The newest sample is older than expected for the configured interval.', fix: ['unravis-blackbox status', A + 'unravis-blackbox start'] },
  'recording.folder-missing': { say: 'The recordings folder does not exist.', fix: [A + 'unravis-blackbox start'] },
  'settings.invalid': { say: 'The settings file is not valid.', fix: [A + 'unravis-blackbox apply'] },
  'sql-service.not-configured': { say: 'SQL Server recording is not configured on this machine.', fix: ['Optional: to record SQL Server. ' + A + 'unravis-blackbox install-sql'] },
  'sql-service.not-installed': { say: 'The SQL recording service is not installed, so SQL recording cannot run.', fix: [A + 'unravis-blackbox install-sql', 'Run the grant it prints in SQL Server Management Studio', A + 'unravis-blackbox enable-sql'] },
  'sql-service.stopped': { say: 'The SQL recording service is installed but stopped.', fix: [A + 'unravis-blackbox enable-sql'] },
  'sql-reader.not-configured': { say: 'SQL Server recording is not configured on this machine.', fix: ['Optional: to record SQL Server. ' + A + 'unravis-blackbox install-sql'] },
  'sql-reader.not-installed': { say: 'The SQL reader cannot run because the SQL service is not installed.', fix: [A + 'unravis-blackbox install-sql'] },
  'sql-reader.stopped': { say: 'The SQL reader is not sampling because the SQL service is stopped.', fix: [A + 'unravis-blackbox enable-sql'] },
  'sql-reader.login': { say: 'SQL Server refused the Windows login. Run the grant, then enable-sql.', fix: ['Run the grant in SQL Server Management Studio', A + 'unravis-blackbox enable-sql'] },
  'sql-port.not-configured': { say: 'SQL Server recording is not configured on this machine.', fix: ['Optional: to record SQL Server. ' + A + 'unravis-blackbox install-sql'] },
  'sql-port.port-not-set': { say: 'probe.port is not set, so the SQL reader dials the default port 1433, and nothing is listening there.', fix: ['Find the port SQL Server listens on (SQL Server Configuration Manager, TCP/IP properties), or start SQL Server if it is stopped.', A + 'unravis-blackbox config set probe.port <the port SQL Server listens on>', 'unravis-blackbox doctor (to check again)'] },
  'sql-install-record.not-configured': { say: 'SQL Server recording is not configured on this machine.', fix: ['Optional: to record SQL Server. ' + A + 'unravis-blackbox install-sql'] },
  'mongo.not-configured': { say: 'MongoDB recording is not configured.', fix: ['Optional: to record MongoDB. ' + A + 'unravis-blackbox config set mongo.status on'] },
  'program-folder-rights.named-account-can-write': { say: "An extra account can change files in the recorder's program folder, so it could replace the recorder program", fix: ['No action is required for the recorder to work (warning only: the named account can change files in the program folder, so it could replace the recorder program).'] },
  'any.needs-admin': { say: 'Skipped because this command is not running as administrator.', fix: ['Run this command from an elevated (Run as administrator) prompt'] }
};
const ORDER = ['elevation', 'host-service', 'recording', 'settings', 'sql-service', 'sql-reader', 'sql-port', 'sql-install-record', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];
/* UI-only: plain titles and "follows from" links. */
const TITLE = { 'elevation': 'Administrator rights', 'host-service': 'Recorder service', 'recording': 'Recording', 'settings': 'Settings file', 'sql-service': 'SQL service', 'sql-reader': 'SQL reader', 'sql-port': 'SQL Server port', 'sql-install-record': 'SQL install record', 'mongo': 'MongoDB', 'redis': 'Redis', 'program-folder-rights': 'Program folder rights', 'leftovers': 'Leftover files' };
const FOLLOWS = { 'recording': ['host-service'], 'sql-reader': ['sql-service', 'sql-port'], 'sql-install-record': ['sql-service'] };
const RANK = ['host-service', 'settings', 'recording', 'sql-port', 'sql-service', 'sql-install-record', 'sql-reader', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];

function mk(id, state, reason) {
  const e = REG[id + '.' + reason] || REG['any.' + reason] || { say: '', fix: [] };
  return { id, state, reason: reason || '', say: e.say, fix: state === 'ok' ? [] : e.fix.slice() };
}
function evalChecks(pc, elev) {
  const el = pc.elevatedApp || !!elev, c = [];
  c.push(el ? mk('elevation', 'ok', '') : mk('elevation', 'warn', 'not-elevated'));
  c.push(pc.host === 'running' ? mk('host-service', 'ok', '') : mk('host-service', 'fail', pc.host === 'none' ? 'not-installed' : pc.host === 'disabled' ? 'start-disabled' : 'stopped'));
  c.push(pc.folder === 'missing' ? mk('recording', 'fail', 'folder-missing') : pc.host === 'none' ? mk('recording', 'fail', 'no-samples') : (pc.host !== 'running' || pc.stuck) ? mk('recording', 'fail', 'late') : mk('recording', 'ok', ''));
  c.push(pc.settings === 'invalid' ? mk('settings', 'fail', 'invalid') : mk('settings', 'ok', ''));
  const sqlOn = pc.sqlWanted || pc.sqlSvc !== 'none';
  if (!sqlOn) { for (const id of ['sql-service', 'sql-reader', 'sql-port']) c.push(mk(id, 'skipped', 'not-configured')); }
  else {
    c.push(pc.sqlSvc === 'none' ? mk('sql-service', 'fail', 'not-installed') : pc.sqlSvc === 'stopped' ? mk('sql-service', 'fail', 'stopped') : mk('sql-service', 'ok', ''));
    c.push(pc.sqlSvc === 'none' ? mk('sql-reader', 'skipped', 'not-installed') : pc.sqlSvc === 'stopped' ? mk('sql-reader', 'skipped', 'stopped') : !pc.grant ? mk('sql-reader', 'fail', 'login') : mk('sql-reader', 'ok', ''));
    c.push(pc.sqlSvc === 'none' ? mk('sql-port', 'skipped', 'not-configured') : pc.port === 'not-set' ? mk('sql-port', 'fail', 'port-not-set') : mk('sql-port', 'ok', ''));
  }
  c.push(!el ? mk('sql-install-record', 'skipped', 'needs-admin') : !sqlOn ? mk('sql-install-record', 'skipped', 'not-configured') : mk('sql-install-record', 'ok', ''));
  c.push(mk('mongo', 'ok', ''), mk('redis', 'ok', ''));
  c.push(!el ? mk('program-folder-rights', 'skipped', 'needs-admin') : pc.rights === 'wide' ? mk('program-folder-rights', 'warn', 'named-account-can-write') : mk('program-folder-rights', 'ok', ''));
  c.push(mk('leftovers', 'ok', ''));
  return c;
}

/* UI-only: group the checks into what the person sees. */
function analyse(checks) {
  const by = Object.fromEntries(checks.map(c => [c.id, c]));
  const bad = checks.filter(c => (c.state === 'fail' || c.state === 'unknown') );
  const warn = checks.filter(c => c.state === 'warn' && c.id !== 'elevation');
  const admin = checks.filter(c => c.state === 'skipped' && c.reason === 'needs-admin');
  const optional = checks.filter(c => c.state === 'skipped' && c.reason === 'not-configured');
  const other = checks.filter(c => c.state === 'skipped' && c.reason !== 'needs-admin' && c.reason !== 'not-configured');
  const fine = checks.filter(c => c.state === 'ok');
  // roots: a failing check is a root unless a check it follows from also fails
  const failing = new Set(bad.map(c => c.id));
  const roots = bad.filter(c => !(FOLLOWS[c.id] || []).some(p => failing.has(p)));
  roots.sort((a, b) => RANK.indexOf(a.id) - RANK.indexOf(b.id));
  const followers = id => bad.filter(c => c.id !== id && (FOLLOWS[c.id] || []).includes(id));
  const alsoOther = other.filter(c => (FOLLOWS[c.id] || []).some(p => failing.has(p)));
  return { by, bad, warn, admin, optional, other, fine, roots, followers, alsoOther };
}
const HEAD = {
  'host-service.not-installed': 'The recorder is not installed on this PC',
  'host-service.stopped': 'The recorder is not running',
  'host-service.start-disabled': 'The recorder is switched off in Windows',
  'recording.folder-missing': 'The recordings folder is missing',
  'recording.no-samples': 'Nothing is being recorded yet',
  'recording.late': 'The recorder has stopped recording',
  'settings.invalid': "The recorder's settings file is damaged",
  'sql-service.not-installed': 'SQL recording is not set up on this PC',
  'sql-service.stopped': 'SQL recording is switched off',
  'sql-reader.login': 'SQL Server refused the recorder',
  'sql-port.port-not-set': 'The recorder cannot find SQL Server'
};
const FOLDHEAD = { 'recording': 'Recording' };
/* Plain explanation for the step list: UI-only, keyed by command. */
const CMD = {
  'unravis-blackbox start': { t: 'Start the recorder', does: 'It only starts the recorder service.', see: 'The command finishes without an error. Recording resumes within about 15 seconds.' },
  'unravis-blackbox install': { t: 'Install the recorder on this PC', does: 'It adds the recorder service and starts it. It prints a read key once.', see: 'It prints a read key once. Keep it. Then the service is running.' },
  'unravis-blackbox install-sql': { t: 'Add the SQL recording service', does: 'It only adds the recorder\u2019s own SQL service. It changes nothing in SQL Server.', see: 'It says the SQL service is installed and prints the grant script for the next step.' },
  'unravis-blackbox enable-sql': { t: 'Turn SQL recording on', does: 'It starts the SQL reader with the recorder\u2019s own Windows login.', see: 'It says SQL collection is on. The first samples show in a minute.' },
  'unravis-blackbox apply': { t: 'Rewrite the settings file', does: 'It writes the recorder\u2019s settings file again and restarts the recorder. Your recordings are not touched.', see: 'It says the settings were saved and the recorder restarted.' },
  'sc.exe config UnravisBlackbox start= auto': { t: 'Let Windows start the recorder', does: 'It switches the recorder service from disabled to automatic start. It changes nothing else.', see: 'It prints [SC] ChangeServiceConfig SUCCESS.' },
  'unravis-blackbox config set probe.port': { t: 'Tell the recorder which port SQL Server uses', does: 'It saves this one number in the recorder\u2019s settings. It does not touch SQL Server.', see: 'It says the setting was saved.' },
  'unravis-blackbox doctor': { t: 'Run the full check', does: 'It runs the same read-only check again with administrator rights, so the skipped checks can run. It changes nothing.', see: 'It prints one line per check and the steps for anything not fine.' },
  'unravis-blackbox status': { t: 'Read the recorder status', approval: false, does: 'It only reads the recorder state. No administrator approval is needed.', see: 'It prints the recorder state and the last sample time.' },
  'unravis-blackbox bundle --since 2h': { t: 'Save a bundle for support', noRecheck: true, does: 'It saves the last 2 hours of the recorder\u2019s own notes into one zip. It changes no settings.', see: 'It writes one zip into the recordings folder, under snapshots.' }
};
/* Simulated machine states for the guide. */
const BASE = { host: 'running', settings: 'ok', folder: 'ok', sqlWanted: false, sqlSvc: 'none', grant: false, port: 'ok', rights: 'ok', elevatedApp: false, hostName: 'WEB-A' };
const SCEN = {
  healthy: { label: 'Healthy', pc: {} },
  stopped: { label: 'Recorder stopped', pc: { host: 'stopped' } },
  notinstalled: { label: 'Recorder not installed', pc: { host: 'none' } },
  sqlmissing: { label: 'SQL service missing', pc: { sqlWanted: true, sqlSvc: 'none' } },
  two: { label: 'Two problems (real payload)', pc: { sqlSvc: 'stopped', grant: true, port: 'not-set' } },
  disabled: { label: 'Recorder disabled in Windows', pc: { host: 'disabled' } },
  settings: { label: 'Settings damaged', pc: { settings: 'invalid' } },
  folder: { label: 'Recordings folder missing', pc: { folder: 'missing' } },
  login: { label: 'SQL login refused', pc: { sqlSvc: 'running', grant: false } },
  wide: { label: 'Wide folder rights (warning)', pc: { rights: 'wide' } }
};

const SQLIDS = ['sql-service', 'sql-reader', 'sql-port'];
const PORT_FOUND = 1655; /* simulated read-only discovery of the SQL Server TCP port on this PC */
