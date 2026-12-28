<script lang="ts">
  import { acceptMongoOffer, declineMongoOffer, addSource, app, clearCACertificate, clearConnectionDetails, closeConnections, conn, displayLastUsed, finishRecentSetAside, forgetRecent, loadCACertificate, loadRecent, recheckRecents, panels, redactedAddress, saveConnectionDetails, selectAllDatabases, setDatabaseSelected, startNewConnection, testConnection } from '../lib/appState.svelte';
  import Drawer from './Drawer.svelte';
  import { AI_STATUS_WORDS, type AiStatus } from '../lib/aiReadable';
  import { aiReadableView } from '../lib/aiReadableView.svelte';
  import { api } from '../lib/api';
  import { mongoChangeWords } from '../lib/mongoChange';
  import RemoveConfirm from './RemoveConfirm.svelte';
  import SavedFileDamaged from './sources/SavedFileDamaged.svelte';
  import { announceConnectionsChanged } from './sources/connectionMemory';

  // The Connections drawer: saved connection settings, and the form that tests a MongoDB connection and adds its databases as sources.
  // Esc is not stopped here, as before: the page closes the drawer and hands focus back to the button that opened it.

  // The two tabs follow the usual tab pattern for a screen reader: a tab list, the open tab marked selected, one tab stop for the whole row, and Left, Right,
  // Home and End to move between them. The arrows only move focus; Enter or Space opens the tab, because opening "New connection" clears the form and
  // moves focus into it, which must not happen just by passing over it.
  // BBC-15: the new-connection boxes are not inside a form element, so the browser never offers to save the database password. A form was also what made Enter add
  // the databases; the same is done here by hand, and only while the Add button could be pressed (a disabled button took no Enter before either).
  function onFormKeys(event: KeyboardEvent & { currentTarget: HTMLElement }) {
    if (event.key !== 'Enter' || event.defaultPrevented || event.isComposing) return;
    const target = event.target;
    if (!(target instanceof HTMLInputElement) || !['text', 'password'].includes(target.type)) return;
    const add = event.currentTarget.querySelector<HTMLButtonElement>('[data-add-source]');
    if (!add || add.disabled) return;
    event.preventDefault();
    add.click();
  }
  function onTabKeys(event: KeyboardEvent & { currentTarget: HTMLElement }) {
    if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(event.key)) return;
    const tabs = [...event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]:not(:disabled)')];
    if (!tabs.length) return;
    event.preventDefault();
    const at = tabs.findIndex(tab => tab === document.activeElement);
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 : (Math.max(at, 0) + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length;
    tabs[next].focus();
  }
  // The saved list marks what the AI agent can read. A read that fails shows no mark (the page itself says why).
  let aiMarks = $state<Record<string, AiStatus>>({});
  $effect(() => {
    if (!app.info || app.info.demo) return;
    void api.aiReadable().then((a) => { aiMarks = Object.fromEntries(a.connections.filter((c) => c.status === 'on' || c.status === 'stale').map((c) => [c.id, c.status])); }).catch(() => {});
  });
</script>

<Drawer title="Connections" titleId="connections-title" intro="Saved settings and database sources" closeLabel="Close connections" focusOnOpen stacked={panels.connectionStacked} fixEditor={panels.connectionStacked ? 'mongo' : undefined} busy={conn.sourceBusy} busyText="Adding the databases. Please wait." focusable={'button:not(:disabled), input:not(:disabled), select:not(:disabled), [href], [tabindex]:not([tabindex="-1"])'} stopEscape={panels.connectionStacked} bind:element={panels.drawerElement} onClose={closeConnections}>
  <div class="connection-tabs" role="tablist" aria-label="Connections" tabindex="-1" onkeydown={onTabKeys}><button type="button" role="tab" id="connections-tab-saved" aria-selected={panels.connectionTab === 'saved'} aria-controls="connections-panel-saved" tabindex={panels.connectionTab === 'saved' ? 0 : -1} class:active={panels.connectionTab === 'saved'} disabled={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy} data-cd-tab-saved onclick={() => panels.connectionTab = 'saved'}>Saved connections</button><button type="button" role="tab" id="connections-tab-new" aria-selected={panels.connectionTab === 'new'} aria-controls="connections-panel-new" tabindex={panels.connectionTab === 'new' ? 0 : -1} class:active={panels.connectionTab === 'new'} disabled={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy} data-cd-tab-new onclick={startNewConnection}>New connection</button></div>
  {#if panels.connectionTab === 'saved'}
    <div class="saved-connections-panel" role="tabpanel" id="connections-panel-saved" aria-labelledby="connections-tab-saved">
      {#if conn.recentFileDamaged}<SavedFileDamaged detail={conn.recentDamagedDetail} shared={conn.recentDamagedShared} onRecheck={recheckRecents} onDone={async (name, folder) => { await finishRecentSetAside(name, folder); announceConnectionsChanged(); }} />
      {:else if conn.recentConnections.length}{#each conn.recentConnections as recent (recent.id)}
        <article class="recent-card"><div class="recent-card-copy"><strong>{recent.label}</strong>{#if aiMarks[recent.id]}<span class="ai-mark" class:blocked={aiMarks[recent.id] !== 'on'} data-ai-mark={aiMarks[recent.id]}>{AI_STATUS_WORDS[aiMarks[recent.id]]}</span>{/if}<div class="recent-username"><span>Username</span><b>{recent.username || 'Not provided'}</b></div><small>{redactedAddress(recent.uri)}</small><small>{recent.tlsMode === 'system' ? 'TLS · Verified certificate' : recent.tlsMode === 'custom' ? 'TLS · Certificate file' : recent.tlsMode === 'insecure' ? 'TLS · Verification skipped' : recent.tlsMode === 'off' ? 'TLS off' : 'TLS · From address'} · {recent.collection || 'ApiAuditLog'}</small><small>Saved {displayLastUsed(recent.lastUsedAt)}</small>{#if recent.hasCredentials}<span class="saved-badge">Password saved on this account</span>{/if}</div>{#if !app.info?.demo}<div class="recent-card-actions"><button class="quiet-button" data-cd-use-settings disabled={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy} onclick={() => { if (conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy) return; clearConnectionDetails(); loadRecent(recent); panels.connectionTab = 'new'; }}>{conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy ? 'Working…' : 'Use settings'}</button><RemoveConfirm label={recent.label} locked={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy} remove={() => forgetRecent(recent)} /></div>{/if}</article>
      {/each}{:else}<div class="drawer-empty"><strong>No saved connections</strong><p>Save connection settings to load them here later.</p>{#if !app.info?.demo}<button class="primary-button" data-cd-create onclick={startNewConnection}>Create a connection</button>{/if}</div>{/if}
      {#if !app.info?.demo}<button type="button" class="quiet-button" data-ai-readable onclick={() => { closeConnections(); aiReadableView.show(); }}>Let the AI agent read this</button>{/if}
      {#if conn.recentSetAsideNote}<p class="connection-status field-note" role="status" data-set-aside-note>{conn.recentSetAsideNote}</p>{/if}
      {#if conn.recentHistoryError}<p class="connection-status warning" role="status">{conn.recentHistoryError}</p>{/if}
      {#if conn.recentSaveError}<p class="connection-status warning" role="status">{#if conn.recentSaveErrorStage}<span class="error-stage">{conn.recentSaveErrorStage}</span>{/if}{conn.recentSaveError}</p>{/if}
      {#if conn.recentSaveSuccess}<p class="connection-status" role="status">{conn.recentSaveSuccess}</p>{/if}
    </div>
  <!-- Opened by a fix button of the Blackbox pop-up, the new-connection form is shown in the demo too, so the fix button always leads to real boxes. -->
  {:else}
  <div role="tabpanel" id="connections-panel-new" aria-labelledby="connections-tab-new">
  {#if !app.info?.demo || panels.connectionStacked}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="source-form" role="group" aria-label="New connection" onkeydown={onFormKeys}>
    {#if conn.sourceError}<div class="inline-error" role="alert">{conn.sourceError}</div>{/if}
    {#if conn.mongoOffer}
      {@const words = mongoChangeWords(conn.mongoOffer.change, conn.mongoOffer.message)}
      <!-- BL-AUD-061: the held MongoDB version change, as the approved mongo-version-offer prototype draws it (state 2). -->
      <div class="mongo-offer" role="alert" data-mongo-offer>
        <p><b>{words.head}</b></p>
        <p>{words.body}</p>
        <div class="mongo-offer-actions">
          <button type="button" class="primary-button" data-mongo-accept onclick={acceptMongoOffer} disabled={conn.mongoAccepting || conn.sourceBusy}>Accept and open</button>
          <button type="button" class="secondary-button" data-mongo-not-now onclick={declineMongoOffer} disabled={conn.mongoAccepting || conn.sourceBusy}>Not now</button>
        </div>
      </div>
    {/if}
    {#if conn.mongoAccepted}<p class="connection-status mongo-accepted" role="status" data-mongo-accepted>{conn.mongoAccepted}</p>{/if}
    {#if conn.sourceSuccess}<p class="connection-status" role="status">{conn.sourceSuccess}</p>{/if}
    {#if conn.recentSaveError}<p class="connection-status warning" role="status">{#if conn.recentSaveErrorStage}<span class="error-stage">{conn.recentSaveErrorStage}</span>{/if}{conn.recentSaveError}</p>{/if}
    {#if conn.recentSaveSuccess}<p class="connection-status" role="status">{conn.recentSaveSuccess}</p>{/if}
    <fieldset class="connection-section">
    <legend>Connection</legend>
    <label for="source-label">Connection name</label><input id="source-label" bind:value={conn.addLabel} placeholder="UK production" autocomplete="off" disabled={conn.sourceBusy} />
    <label for="source-uri">Server / connection address</label><input id="source-uri" bind:value={conn.addUri} type="text" placeholder="uk-01-mongo.brainpayroll.co.uk" autocomplete="off" disabled={conn.sourceBusy} />
    <p class="field-note">Enter a host name (uses MongoDB port 27017) or a full mongodb:// or mongodb+srv:// address.</p>
    </fieldset>
    <fieldset class="connection-section">
    <legend>Authentication</legend>
    <label for="source-account">Username</label><input id="source-account" name="db-account" bind:value={conn.addUsername} type="text" autocomplete="off" data-1p-ignore data-lpignore="true" disabled={conn.sourceBusy} />
    <label for="source-cred">Password</label><input id="source-cred" name="db-cred-source" bind:value={conn.addPassword} type="password" autocomplete="new-password" data-1p-ignore data-lpignore="true" disabled={conn.sourceBusy} />
    {#if conn.savedCredentialAvailable && conn.savedConnectionId && !conn.addPassword}
      <p class="field-note saved-password-note" role="status">
        {conn.savedCredentialSessionOnly ? 'Password is available for this session only; it is not saved to this Windows account.' : 'A saved password will be used. The server never returns it to this page.'}
      </p>
    {:else if conn.savedConnectionId && !conn.addPassword}
      <p class="field-note" role="status">This recent has no saved password. Enter it again before testing; the server never returns passwords to this page.</p>
    {/if}
    <details class="auth-options">
      <summary>Authentication database</summary>
      <label for="source-auth-source">Authentication database</label><input id="source-auth-source" bind:value={conn.addAuthSource} placeholder="URI setting or admin" autocomplete="off" disabled={conn.sourceBusy} />
      <p class="field-note">Where this user account was created. It can differ from the audit database you select after connecting.</p>
    </details>
    </fieldset>
    <fieldset class="connection-section">
    <legend>SSL / TLS</legend>
    <label for="source-tls">Encryption and server trust</label>
    <select id="source-tls" bind:value={conn.addTLSMode} disabled={conn.sourceBusy}>
      <option value="system">On — verify certificate</option>
      <option value="custom">On — use certificate file</option>
      <option value="insecure">On — skip verification (advanced)</option>
      <option value="uri">From connection URI</option>
      <option value="off">Off</option>
    </select>
    {#if conn.addTLSMode === 'system'}<p class="field-note">Uses Windows trusted certificates to verify the server and encrypt traffic.</p>{/if}
    {#if conn.addTLSMode === 'custom'}
      <p class="field-note">For a private CA or self-signed server: import its public certificate (.pem/.crt). This verifies the server; it is not a client certificate or private key.</p>
      <label for="source-ca-file">Certificate authority file</label>
      <input id="source-ca-file" bind:this={conn.caCertificateInput} type="file" accept=".pem,.crt,application/x-pem-file" onchange={loadCACertificate} disabled={conn.sourceBusy} />
      {#if conn.caCertificateName}<div class="certificate-file"><span>{conn.caCertificateName} · {Math.ceil(new TextEncoder().encode(conn.addCACertificate).length / 1024)} KiB</span><button class="quiet-button" type="button" data-cd-clear-cert onclick={clearCACertificate} disabled={conn.sourceBusy}>Clear certificate</button></div>{/if}
    {/if}
    {#if conn.addTLSMode === 'insecure'}<div class="tls-insecure-warning" role="alert"><strong>Certificate verification is disabled.</strong> Traffic remains encrypted, but the server certificate and host name are not checked. Accepts self-signed and other unverified certificates. Use only for a trusted network or temporary diagnosis.</div>{/if}
    {#if conn.addTLSMode === 'off'}<p class="field-note">Traffic is not encrypted. Use only when the server is on a trusted local network.</p>{/if}
    </fieldset>
    <div class="remember-password-control">
      <label><input type="checkbox" bind:checked={conn.rememberPassword} disabled={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy} /> <span>Save password on this Windows account</span></label>
      <p class="field-note">Applied when you save these details. You can change it before saving. Passwords are encrypted for the current Windows user when saved.</p>
    </div>
    <button class="secondary-button full-button" type="button" data-cd-test onclick={testConnection} disabled={conn.connectionTesting || conn.sourceBusy || conn.historyMutationBusy || !conn.addUri.trim()}>{conn.connectionTesting ? 'Testing connection…' : 'Test connection & load databases'}</button>
    <button class="quiet-button full-button save-connection-button" type="button" data-cd-save onclick={saveConnectionDetails} disabled={conn.connectionTesting || conn.sourceBusy || conn.historyMutationBusy || conn.forgetInProgress || !conn.addUri.trim() || !conn.addCollection.trim() || (conn.addTLSMode === 'custom' && !conn.addCACertificate)}>{conn.historyMutationBusy ? 'Saving connection…' : 'Save connection'}</button>
    <p class="field-note">You can save these details even if the server is unavailable. Saving does not test or connect to the database.</p>
    <button class="quiet-button clear-connection" type="button" data-cd-clear-details onclick={clearConnectionDetails} disabled={conn.sourceBusy || (!conn.addUri && !conn.addUsername && !conn.addPassword && !conn.addAuthSource && conn.addTLSMode === 'system' && !conn.addCACertificate && !conn.savedConnectionId && !conn.discoveredDatabases.length)}>Clear connection details</button>
    {#if conn.connectionTesting}<p class="connection-status" role="status">Testing credentials and discovering databases…</p>{:else if conn.historyMutationBusy}<p class="connection-status" role="status">Updating recent connection…</p>{/if}
    {#if conn.connectionTestedSignature === conn.connectionSignature && !conn.manualDatabase}
      {#if conn.discoveredDatabases.length}
        <section class="database-discovery" aria-label="Available databases">
          <div class="database-heading"><strong>Select databases</strong><span>{conn.selectedDatabases.length} selected · {app.remainingSourceSlots} profile slots remaining</span></div>
          <div class="database-actions"><button type="button" class="quiet-button" data-cd-select-all onclick={selectAllDatabases} disabled={conn.sourceBusy || app.remainingSourceSlots === 0}>Select all</button><button type="button" class="quiet-button" data-cd-clear-selection onclick={() => { conn.selectedDatabases = []; conn.sourceError = ''; conn.sourceSuccess = ''; }} disabled={conn.sourceBusy || !conn.selectedDatabases.length}>Clear selection</button></div>
          <div class="database-checks">
            {#each conn.availableDatabases as database}
              <label class="database-option"><input type="checkbox" checked={conn.selectedDatabases.includes(database)} disabled={conn.sourceBusy || (!conn.selectedDatabases.includes(database) && conn.selectedDatabases.length >= app.remainingSourceSlots)} onchange={(event) => setDatabaseSelected(database, event.currentTarget.checked)} /><span>{database}</span></label>
            {/each}
          </div>
          {#if conn.completedDatabases.length}<p class="field-note">{conn.completedDatabases.length} database{conn.completedDatabases.length === 1 ? ' was' : 's were'} already added from this connection and removed from the available choices.</p>{/if}
          {#if conn.availableDatabases.length > app.remainingSourceSlots}<p class="field-note">This utility supports up to {app.maxSources} source profiles. Select up to the {app.remainingSourceSlots} remaining slot{app.remainingSourceSlots === 1 ? '' : 's'}; you can add the other databases later.</p>{/if}
        </section>
      {:else}
        <p class="connection-status" role="status">Connection succeeded, but the server returned no database names.</p>
      {/if}
      {#if conn.connectionWarning}<p class="connection-status warning" role="status">{conn.connectionWarning}</p>{/if}
    {/if}
    {#if conn.connectionError}<div class="inline-error" role="alert">{#if conn.connectionErrorStage}<span class="error-stage">{conn.connectionErrorStage}</span>{/if}{conn.connectionErrorContext ? `${conn.connectionErrorContext}: ` : ''}{conn.connectionError}</div>{/if}
    <button class="quiet-button manual-database-toggle" type="button" data-cd-manual-toggle aria-expanded={conn.manualDatabase} disabled={conn.sourceBusy} onclick={() => { conn.manualDatabase = !conn.manualDatabase; conn.manualDatabaseName = ''; conn.selectedDatabases = []; }}>
      {conn.manualDatabase ? 'Choose a discovered database instead' : 'Enter database manually'}
    </button>
    {#if conn.manualDatabase}
      <label for="source-database-manual">Database name</label><input id="source-database-manual" bind:value={conn.manualDatabaseName} placeholder="payroll" autocomplete="off" disabled={conn.sourceBusy} />
      <p class="field-note">Use this when your account can read a database but cannot list database names. Saving still verifies access.</p>
    {/if}
    <label for="source-collection">Audit log collection</label><input id="source-collection" bind:value={conn.addCollection} placeholder="ApiAuditLog" autocomplete="off" disabled={conn.sourceBusy} />
    <p class="field-note">Exact collection where API logs are stored. Defaults to ApiAuditLog.</p>
    <button class="primary-button full-button" type="button" data-add-source onclick={addSource} disabled={conn.sourceBusy || conn.connectionTesting || conn.historyMutationBusy || (conn.addTLSMode === 'custom' && !conn.addCACertificate) || app.remainingSourceSlots === 0 || !conn.addLabel.trim() || !conn.addUri.trim() || !(conn.manualDatabase ? conn.manualDatabaseName.trim() : conn.selectedDatabases.length) || !conn.addCollection.trim() || (!conn.manualDatabase && conn.connectionTestedSignature !== conn.connectionSignature)}>{conn.sourceBusy ? 'Adding databases…' : conn.manualDatabase ? 'Add database' : 'Add selected databases'}</button>
    <p class="field-note">Credentials are used to test and save each database profile; they are not shown in the source list.</p>
  </div>
  {:else}
  <div class="drawer-empty" data-demo-connections><strong>This is the demo</strong><p>The demo uses sample data, so new connections cannot be added here.</p></div>
  {/if}
  </div>
  {/if}
</Drawer>

<style>
  .ai-mark { align-self: flex-start; border: 1px solid var(--accent); color: var(--accent); border-radius: 12px; padding: 1px 10px; font-size: 12px; font-weight: 600; }
  .ai-mark.blocked { border: 1px dashed var(--warn); color: var(--warn); }
</style>
