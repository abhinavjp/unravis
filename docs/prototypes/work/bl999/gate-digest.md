
## mongodb-form-use-a-saved-connection-connection-address-encry-0ca62a|form-state|FAIL (334 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Type a new connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
- visible text lines
  proto: ["×","web","This PC","MongoDB","Not set up","?","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","Show password","Login database (optional)","Back","Test only","Start recording"]
  built: ["×","web","This PC","MongoDB","Not set up","?","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","Show password","Windows will ask you to approve this once: choose Yes in the box that appears. Unravis does not keep this password. How i
- nested scroll areas
  proto: 
  built: 1
- element styles (4)
  proto: ["div.pop-body[0] size: 978x636","div.detail-wrap[0] size: 640x596","div.fields[0] size: 640x536","div.fld[5] size: 640x60"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x691","div.fields[0] size: 640x631","div.fld[5] size: 640x83"]

## redis|form-state|MISSING (144 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > Standard Server figures and slow commands.
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"Redis","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"Redis","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures and slow commands.","disabled":false,"expanded":null,"checked":true,"selected":null},{"role":"radio","name":"Everything Adds l
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures and slow commands.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds latency spikes and client counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Slow commands When it happened, how long it took and the command name. No keys, no v
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","Redis","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Starting point","Standard","Server figures and slow commands.","Everything","Adds latency spikes and client counts.","Custom","Tick the groups you want.","Standard set. Change any setting and this becomes Custom.","Choose what to record","Server figures"
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## redis-form-use-a-saved-connection-server-locked-this-pc-only-fbdd5c|form-state|FAIL (122 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Type a new connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
- visible text lines
  proto: ["×","web","This PC","Redis","Not set up","?","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password (optional)","Leave it empty if Redis has no password. Ask whoever runs Redis if you are not 
  built: ["×","web","This PC","Redis","Not set up","?","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password (optional)","Leave it empty if Redis has no password. Ask whoever runs Redis if you are not 
- nested scroll areas
  proto: 
  built: 1
- element styles (3)
  proto: ["div.pop-body[0] size: 978x631","div.detail-wrap[0] size: 640x591","div.fields[0] size: 640x531"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x662","div.fields[0] size: 640x602"]

## mongodb|form-state|MISSING (102 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Start recording > Standard Server figures only.
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures only.","disabled":false,"expanded":null,"checked":true,"selected":null},{"role":"radio","name":"Everything Adds running oper
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures only.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds running operations and slow counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Operations running now How many operations the server is working on at this moment.","type":"ch
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","MongoDB","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Starting point","Standard","Server figures only.","Everything","Adds running operations and slow counts.","Custom","Tick the groups you want.","Standard set. Change any setting and this becomes Custom.","Choose what to record","Operations running now",
  built: ["×","web","This PC","MongoDB","Recording","?","Open status","Close","Recording started on this PC. Recording mongodb://localhost:27017. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## overview|screen|MISSING (97 states, e.g. Nothing needs you now)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > Done
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"Nothing needs you now","level":3}]
  built: [{"text":"web This PC","level":2},{"text":"Redis","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Open charts: web","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Recorder Recording Every 15 s. Last read 3 Dec, 16:16.","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"SQL Server Off Optional. You have not turned this on.","disabled":false,"expanded":null,"checked":null,"selected":null},{"r
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- visible text lines
  proto: ["×","web","This PC","Nothing needs you now","Redis saved. Connection works.","Open charts","Recorder","Recording","Every # s. Last read # Dec, #:#.","SQL Server","Off","Optional. You have not turned this on.","Redis","Recording","Reads the basic health numbers.","MongoDB","Not set up","Not found on this PC. Set it up only if you use it.","Disk space","All fine","#% free. Recording stops below #% free.","Gaps","Old gaps","# gaps, longest #.# h.","Files","All fine","# files, kept # days.","Time z
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (10)
  proto: ["div.pop-body[0] size: 978x484","button.btn[0] display: inline-flex","button.btn[0] size: 128x40","span.chip.good[0] gap: 4px","span.chip.good[0] paddingRight: 8px","span.chip.good[0] paddingLeft: 8px","span.chip.good[0] lineHeight: 16.2px","span.chip.good[0] textAlign: left","span.chip.good[0] size: 88x18","div.pop-foot[0] size: 978x65"]
  built: ["div.pop-body[0] size: 978x419","button.btn[0] display: flex","button.btn[0] size: 65x40","span.chip.good[0] gap: 6px","span.chip.good[0] paddingRight: 10px","span.chip.good[0] paddingLeft: 10px","span.chip.good[0] lineHeight: 18px","span.chip.good[0] textAlign: start","span.chip.good[0] size: 94x20","div.pop-foot[0] size: 978x130"]
- built path
  proto: 
  built: "MISSING at step 5: button \"Done\" · locator.waitFor: Timeout 4000ms exceeded."

## mongodb-form-use-a-saved-connection-connection-address-encry-0ca62a|screen|FAIL (61 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
- visible text lines
  proto: ["×","web","This PC","MongoDB","Not set up","?","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","Show password","Login database (optional)","Back","Test only","Start recording"]
  built: ["×","web","This PC","MongoDB","Not set up","?","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","Show password","Windows will ask you to approve this once: choose Yes in the box that appears. Unravis does not keep this password. How i
- nested scroll areas
  proto: 
  built: 1
- element styles (4)
  proto: ["div.pop-body[0] size: 978x636","div.detail-wrap[0] size: 640x596","div.fields[0] size: 640x536","div.fld[5] size: 640x60"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x691","div.fields[0] size: 640x631","div.fld[5] size: 640x83"]

## redis|screen|MISSING (57 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > Everything Adds latency spikes and client counts. > Save
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"Redis","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"Redis","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Everything","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures and slow commands.","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"radio","name":"Everything Add
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Everything","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures and slow commands.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds latency spikes and client counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Slow commands When it happened, how long it took and the command name. No keys, no v
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","Redis","Recording","?","Port","#","Sign-in","No password","What to record","Now: Everything","Starting point","Standard","Server figures and slow commands.","Everything","Adds latency spikes and client counts.","Custom","Tick the groups you want.","Everything set. Change any setting and this becomes Custom.","Choose what to record","Server figu
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## mongodb|screen|MISSING (57 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Start recording > Everything Adds running operations and slow counts. > Save
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Everything","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures only.","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"radio","name":"Everything Adds running o
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Everything","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures only.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds running operations and slow counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Operations running now How many operations the server is working on at this moment.","type":"ch
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","MongoDB","Recording","?","Port","#","Sign-in","No password","What to record","Now: Everything","Starting point","Standard","Server figures only.","Everything","Adds running operations and slow counts.","Custom","Tick the groups you want.","Everything set. Change any setting and this becomes Custom.","Choose what to record","Operations running n
  built: ["×","web","This PC","MongoDB","Recording","?","Open status","Close","Recording started on this PC. Recording mongodb://localhost:27017. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## redis-form-use-a-saved-connection-server-locked-this-pc-only-fbdd5c|screen|FAIL (51 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
- visible text lines
  proto: ["×","web","This PC","Redis","Not set up","?","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password (optional)","Leave it empty if Redis has no password. Ask whoever runs Redis if you are not 
  built: ["×","web","This PC","Redis","Not set up","?","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password (optional)","Leave it empty if Redis has no password. Ask whoever runs Redis if you are not 
- nested scroll areas
  proto: 
  built: 1
- element styles (3)
  proto: ["div.pop-body[0] size: 978x631","div.detail-wrap[0] size: 640x591","div.fields[0] size: 640x531"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x662","div.fields[0] size: 640x602"]

## mongodb-form-use-a-saved-connection-connection-address-encry-09c74a|form-state|FAIL (40 states, e.g. MongoDB)
path: Open status: web > MongoDB Refused MongoDB refused the saved login. > Change the whole connection > Type a new connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
- visible text lines
  proto: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password","MongoDB refused the saved login. Type the new password.","Show password","Login database (optional)","Back","Test on
  built: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password","MongoDB refused the saved login. Type the new password.","Show password","Windows will ask you to approve this once:
- element styles (3)
  proto: ["div.detail-wrap[0] size: 640x660","div.fields[0] size: 640x559","div.fld[5] size: 640x60"]
  built: ["div.detail-wrap[0] size: 640x755","div.fields[0] size: 640x654","div.fld[5] size: 640x83"]

## redis-form-use-a-saved-connection-server-locked-this-pc-only-3c8c0d|form-state|FAIL (36 states, e.g. Redis)
path: Open status: web > Redis Refused Redis refused the saved password. > Change the whole connection > Type a new connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
- visible text lines
  proto: ["×","web","This PC","Redis","Refused","?","Redis refused the saved password.","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password","Redis refused the saved password. Type the new password. 
  built: ["×","web","This PC","Redis","Refused","?","Redis refused the saved password.","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password","Redis refused the saved password. Type the new password. 
- nested scroll areas
  proto: 
  built: 1
- element styles (3)
  proto: ["div.pop-body[0] size: 978x672","div.detail-wrap[0] size: 640x632","div.fields[0] size: 640x531"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x703","div.fields[0] size: 640x602"]

## redis|fold|MISSING (30 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > What to record Now: Standard
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Back","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Change the whole connection","disabled":false,"expan
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":false,"checked":null,"selected":null}]
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","Redis","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Back","Change the whole connection","Done"]
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (7)
  proto: ["div.pop-body[0] size: 978x484","div.detail-wrap[0] size: 640x339","div.good.result[0] size: 640x38","div.pop-foot[0] size: 978x65","button.btn[0] size: 61x40","div.foot-r[0] size: 287x40","button.btn.primary[0] size: 64x40"]
  built: ["div.pop-body[0] size: 978x419","div.detail-wrap[0] size: 640x40","div.good.result[0] size: 938x57","div.pop-foot[0] size: 978x130","button.btn[0] size: 65x40","div.foot-r[0] size: 181x40","button.btn.primary[0] size: 108x40"]
- built path
  proto: 
  built: "MISSING at step 5: summary \"What to record Now: Standard\" · locator.waitFor: Timeout 4000ms exceeded."

## mongodb|fold|MISSING (30 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Start recording > What to record Now: Standard
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Back","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Change the whole connection","disabled":false,"exp
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":false,"checked":null,"selected":null}]
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","MongoDB","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Back","Change the whole connection","Done"]
  built: ["×","web","This PC","MongoDB","Recording","?","Open status","Close","Recording started on this PC. Recording mongodb://localhost:27017. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (7)
  proto: ["div.pop-body[0] size: 978x484","div.detail-wrap[0] size: 640x339","div.good.result[0] size: 640x38","div.pop-foot[0] size: 978x65","button.btn[0] size: 61x40","div.foot-r[0] size: 287x40","button.btn.primary[0] size: 64x40"]
  built: ["div.pop-body[0] size: 978x419","div.detail-wrap[0] size: 640x40","div.good.result[0] size: 938x57","div.pop-foot[0] size: 978x130","button.btn[0] size: 65x40","div.foot-r[0] size: 181x40","button.btn.primary[0] size: 108x40"]
- built path
  proto: 
  built: "MISSING at step 5: summary \"What to record Now: Standard\" · locator.waitFor: Timeout 4000ms exceeded."

## mongodb|help|FAIL (29 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > What is MongoDB?
- visible text lines
  proto: ["×","web","This PC","MongoDB","Not set up","?","MongoDB is a database. Apps use it to keep documents. Nothing to do if you do not use it.","Not found on this PC. Nothing is broken. Set it up only if you use it.","State","Not set up","Back","Set up MongoDB recording"]
  built: ["×","web","This PC","MongoDB","Not set up","?","MongoDB is a database. Apps use it to keep documents. Nothing to do if you do not use it. Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.","Not found on this PC. Nothing is broken. Set it up only if you use it.","State","Not set up","Back","Set up MongoDB recording"]
- element styles (2)
  proto: ["div.detail-wrap[0] size: 640x193","div.helpbox[0] size: 640x34"]
  built: ["div.detail-wrap[0] size: 640x229","div.helpbox[0] size: 640x70"]

## redis-form-use-a-saved-connection-server-locked-this-pc-only-fbdd5c|screen|MISSING (27 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > Change the whole connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- form fields
  proto: [{"label":"Use a saved connection","type":"select","required":false,"readonly":false,"placeholder":"","invalid":null,"options":[{"name":"Type a new connection","disabled":false,"selected":true}]},{"label":"Server (locked: this PC only)","type":"text","required":false,"readonly":true,"placeholder":"","invalid":null},{"label":"Port","type":"text","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"User name (optional)","type":"text","required":false,"readonly":false,"place
  built: []
- visible text lines
  proto: ["×","web","This PC","Redis","Recording","?","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password (optional)","Leave it empty if Redis has no password. Ask whoever runs Redis if you are not s
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (7)
  proto: ["div.pop-body[0] size: 978x631","div.detail-wrap[0] size: 640x591","div.pop-foot[0] size: 978x113","button.btn[0] size: 61x40","div.foot-r[0] size: 225x40","button.btn.primary[0] size: 131x40","div.reserve[0] size: 938x40"]
  built: ["div.pop-body[0] size: 978x419","div.detail-wrap[0] size: 640x40","div.pop-foot[0] size: 978x130","button.btn[0] size: 65x40","div.foot-r[0] size: 181x40","button.btn.primary[0] size: 108x40","div.reserve[0] size: 938x57"]
- built path
  proto: 
  built: "MISSING at step 5: button \"Change the whole connection\" · locator.waitFor: Timeout 4000ms exceeded."

## mongodb-form-use-a-saved-connection-connection-address-encry-0ca62a|screen|MISSING (27 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Start recording > Change the whole connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- form fields
  proto: [{"label":"Use a saved connection","type":"select","required":false,"readonly":false,"placeholder":"","invalid":null,"options":[{"name":"Type a new connection","disabled":false,"selected":true},{"name":"Local MongoDB","disabled":false,"selected":false},{"name":"Orders database (password saved)","disabled":false,"selected":false},{"name":"Staging cluster (password saved)","disabled":false,"selected":false}]},{"label":"Connection address","type":"text","required":false,"readonly":false,"placeholde
  built: []
- visible text lines
  proto: ["×","web","This PC","MongoDB","Recording","?","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","Show password","Login database (optional)","Back","Test only","Save and check"]
  built: ["×","web","This PC","MongoDB","Recording","?","Open status","Close","Recording started on this PC. Recording mongodb://localhost:27017. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (7)
  proto: ["div.pop-body[0] size: 978x636","div.detail-wrap[0] size: 640x596","div.pop-foot[0] size: 978x113","button.btn[0] size: 61x40","div.foot-r[0] size: 225x40","button.btn.primary[0] size: 131x40","div.reserve[0] size: 938x40"]
  built: ["div.pop-body[0] size: 978x419","div.detail-wrap[0] size: 640x40","div.pop-foot[0] size: 978x130","button.btn[0] size: 65x40","div.foot-r[0] size: 181x40","button.btn.primary[0] size: 108x40","div.reserve[0] size: 938x57"]
- built path
  proto: 
  built: "MISSING at step 5: button \"Change the whole connection\" · locator.waitFor: Timeout 4000ms exceeded."

## redis-form-use-a-saved-connection-server-locked-this-pc-only-3c8c0d|screen|FAIL (27 states, e.g. Redis)
path: Open status: web > Redis Refused Redis refused the saved password. > Change the whole connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"textbox","name":"Server (locked: this PC only)","disabled
- visible text lines
  proto: ["×","web","This PC","Redis","Refused","?","Redis refused the saved password.","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password","Redis refused the saved password. Type the new password. 
  built: ["×","web","This PC","Redis","Refused","?","Redis refused the saved password.","Use a saved connection","No saved Redis connections yet.","Server (locked: this PC only)","Redis is read on this PC, so the server name cannot change. To read Redis on another server, install Unravis on that server.","Port","Redis usually listens on port 6379.","User name (optional)","Leave it empty to use the default user. Needs Redis 6 or newer.","Password","Redis refused the saved password. Type the new password. 
- nested scroll areas
  proto: 
  built: 1
- element styles (3)
  proto: ["div.pop-body[0] size: 978x672","div.detail-wrap[0] size: 640x632","div.fields[0] size: 640x531"]
  built: ["div.pop-body[0] size: 978x688","div.detail-wrap[0] size: 640x703","div.fields[0] size: 640x602"]

## redis|help|FAIL (23 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > What is Redis?
- visible text lines
  proto: ["×","web","This PC","Redis","Not set up","?","Redis is a database. Apps use it as a fast store. Nothing to do if you do not use it.","Not found on this PC. Nothing is broken. Set it up only if you use it.","State","Not set up","Back","Set up Redis recording"]
  built: ["×","web","This PC","Redis","Not set up","?","Redis is a database. Apps use it as a fast store. Nothing to do if you do not use it. Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.","Not found on this PC. Nothing is broken. Set it up only if you use it.","State","Not set up","Back","Set up Redis recording"]
- element styles (2)
  proto: ["div.detail-wrap[0] size: 640x193","div.helpbox[0] size: 640x34"]
  built: ["div.detail-wrap[0] size: 640x211","div.helpbox[0] size: 640x52"]

## recorder|screen|MISSING (20 states, e.g. Recorder)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording > Done > Recorder Recording Every 15 s. Last read 3 Dec, 16:16.
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"Recorder","level":3}]
  built: [{"text":"web This PC","level":2},{"text":"Redis","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Recorder?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Recommended, every 15 s","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Back","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Take a snapshot","disabled":false,
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Recommended, every 15 s","disabled":false,"expanded":false,"checked":null,"selected":null}]
  built: []
- visible text lines
  proto: ["×","web","This PC","Recorder","Recording","?","State","Recording","Reads","every # seconds when running","Last reading","# Dec, #:#","Program version","#.#.#-rc.#","Computer","DESKTOP-QQDVSD#","Also watching","a network service","What to record","Now: Recommended, every # s","Back","Take a snapshot","Saves the current state to a file.","Stop recorder"]
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]
- element styles (7)
  proto: ["div.pop-body[0] size: 978x462","div.detail-wrap[0] size: 640x342","h3#dt[0] size: 84x30","div.pop-foot[0] size: 978x87","div.foot-row[0] size: 938x62","button.btn[0] size: 61x40","div.foot-r[0] size: 293x62"]
  built: ["div.pop-body[0] size: 978x419","div.detail-wrap[0] size: 640x40","h3#dt[0] size: 52x30","div.pop-foot[0] size: 978x130","div.foot-row[0] size: 938x40","button.btn[0] size: 65x40","div.foot-r[0] size: 181x40"]

## redis|form-state|FAIL (15 states, e.g. Redis)
path: Open status: web > Redis Not set up Not found on this PC. Set it up only if you > Set up Redis recording > Start recording
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"Redis","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"Redis","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures and slow commands.","disabled":false,"expanded":null,"checked":true,"selected":null},{"role":"radio","name":"Everything Adds l
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is Redis?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures and slow commands.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds latency spikes and client counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Slow commands When it happened, how long it took and the command name. No keys, no v
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","Redis","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Starting point","Standard","Server figures and slow commands.","Everything","Adds latency spikes and client counts.","Custom","Tick the groups you want.","Standard set. Change any setting and this becomes Custom.","Choose what to record","Server figures"
  built: ["×","web","This PC","Redis","Recording","?","Open status","Close","Recording started on this PC. Recording 127.0.0.1:6379. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## mongodb|form-state|FAIL (15 states, e.g. MongoDB)
path: Open status: web > MongoDB Not set up Not found on this PC. Set it up only if y > Set up MongoDB recording > Start recording
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3},{"text":"Choose what to record","level":4}]
  built: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null},{"role":"radio","name":"Standard Server figures only.","disabled":false,"expanded":null,"checked":true,"selected":null},{"role":"radio","name":"Everything Adds running oper
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"button","name":"Open status","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null}]
- details and summaries
  proto: [{"role":"summary","name":"What to record Now: Standard","disabled":false,"expanded":true,"checked":null,"selected":null}]
  built: []
- form fields
  proto: [{"label":"Standard Server figures only.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Everything Adds running operations and slow counts.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Custom Tick the groups you want.","type":"radio","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Operations running now How many operations the server is working on at this moment.","type":"ch
  built: []
- visible text lines
  proto: ["×","web","This PC","Saved. Connection works.","Next: choose what to record. The Recommended set is ticked. Press Done to keep it, or change it below.","MongoDB","Recording","?","Port","#","Sign-in","No password","What to record","Now: Standard","Starting point","Standard","Server figures only.","Everything","Adds running operations and slow counts.","Custom","Tick the groups you want.","Standard set. Change any setting and this becomes Custom.","Choose what to record","Operations running now",
  built: ["×","web","This PC","MongoDB","Recording","?","Open status","Close","Recording started on this PC. Recording mongodb://localhost:27017. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it."]

## mongodb-form-use-a-saved-connection-connection-address-encry-09c74a|screen|FAIL (12 states, e.g. MongoDB)
path: Open status: web > MongoDB Refused MongoDB refused the saved login. > Change the whole connection
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
- visible text lines
  proto: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password","MongoDB refused the saved login. Type the new password.","Show password","Login database (optional)","Back","Test on
  built: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password","MongoDB refused the saved login. Type the new password.","Show password","Windows will ask you to approve this once:
- element styles (3)
  proto: ["div.detail-wrap[0] size: 640x660","div.fields[0] size: 640x559","div.fld[5] size: 640x60"]
  built: ["div.detail-wrap[0] size: 640x755","div.fields[0] size: 640x654","div.fld[5] size: 640x83"]

## redis-guide-enter-the-redis-password|help|FAIL (9 states, e.g. Redis)
path: Open status: web > Redis Refused Redis refused the saved password. > What is Redis?
- visible text lines
  proto: ["×","web","This PC","Redis","Refused","?","Redis is a database. Apps use it as a fast store.","Step 1","Enter the Redis password","Redis refused the saved password.","Type the password Redis expects for Unravis. Ask whoever runs Redis if you do not have one.","Password","Show password","This could also be the wrong port. Redis is read on this PC, so only the port can change.","Save and check","Change the whole connection","Back"]
  built: ["×","web","This PC","Redis","Refused","?","Redis is a database. Apps use it as a fast store. Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.","Step 1","Enter the Redis password","Redis refused the saved password.","Type the password Redis expects for Unravis. Ask whoever runs Redis if you do not have one.","Password","Show password","This could also be the wrong port. Redis is read on this PC, so on
- element styles (3)
  proto: ["div.pop-body[0] size: 978x494","div.detail-wrap[0] size: 640x454","div.helpbox[0] size: 640x34"]
  built: ["div.pop-body[0] size: 978x512","div.detail-wrap[0] size: 640x472","div.helpbox[0] size: 640x52"]

## mongodb-guide-enter-the-mongodb-sign-in|help|FAIL (6 states, e.g. MongoDB)
path: Open status: web > MongoDB Refused MongoDB refused the saved login. > What is MongoDB?
- visible text lines
  proto: ["×","web","This PC","MongoDB","Refused","?","MongoDB is a database. Apps use it to keep documents.","Step 1","Enter the MongoDB sign-in","MongoDB refused the saved login.","Type the user name and password MongoDB expects.","User name","Password","Ask whoever runs MongoDB for the recorder’s password.","Show password","This could also be the wrong address or port. Change the whole connection to fix it.","Save and check","Change the whole connection","Back"]
  built: ["×","web","This PC","MongoDB","Refused","?","MongoDB is a database. Apps use it to keep documents. Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.","Step 1","Enter the MongoDB sign-in","MongoDB refused the saved login.","Type the user name and password MongoDB expects.","User name","Password","Ask whoever runs MongoDB for the recorder’s password.","Show password","This could also be the wrong addres
- element styles (3)
  proto: ["div.pop-body[0] size: 978x589","div.detail-wrap[0] size: 640x549","div.helpbox[0] size: 640x34"]
  built: ["div.pop-body[0] size: 978x607","div.detail-wrap[0] size: 640x567","div.helpbox[0] size: 640x52"]

## mongodb-form-use-a-saved-connection-connection-address-encry-09c74a|form-state|MISSING (5 states, e.g. MongoDB)
path: Open status: web > MongoDB Refused MongoDB refused the saved login. > Change the whole connection > On: use a certificate file
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3}]
  built: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3},{"text":"Enter the MongoDB sign-in","level":4},{"text":"MongoDB needs a look","level":2}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"textbox","name":"User name","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"textbox","name":"Password","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"checkbox","name":"Show password","disabled":false,"expanded":null,"checked":fal
- form fields
  proto: [{"label":"Use a saved connection","type":"select","required":false,"readonly":false,"placeholder":"","invalid":null,"options":[{"name":"Type a new connection","disabled":false,"selected":true},{"name":"Local MongoDB","disabled":false,"selected":false},{"name":"Orders database (password saved)","disabled":false,"selected":false},{"name":"Staging cluster (password saved)","disabled":false,"selected":false}]},{"label":"Connection address","type":"text","required":false,"readonly":false,"placeholde
  built: [{"label":"User name","type":"text","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Password","type":"password","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Show password","type":"checkbox","required":false,"readonly":false,"placeholder":"","invalid":null}]
- visible text lines
  proto: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password","MongoDB refused the saved login. Type the new password.","Show password","Login database (optional)","Back","Test on
  built: ["×","web","This PC","MongoDB","Refused","?","Step 1","Enter the MongoDB sign-in","MongoDB refused the saved login.","Type the user name and password MongoDB expects.","User name","Password","Ask whoever runs MongoDB for the recorder’s password.","Show password","This could also be the wrong address or port. Change the whole connection to fix it.","Save and check","Change the whole connection","Back","1 of 1","MongoDB needs a look","MongoDB refused the recorder’s password. Press Save and check."
- nested scroll areas
  proto: 1
  built: 

## mongodb-form-use-a-saved-connection-connection-address-encry-0ca62a|form-state|MISSING (1 states, e.g. MongoDB)
path: Open status: web > MongoDB Refused MongoDB refused the saved login. > Change the whole connection > Local MongoDB > Connection address > User name (optional) > Password (optional) > Login database (optional)
- headings in order
  proto: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3}]
  built: [{"text":"web This PC","level":2},{"text":"MongoDB","level":3},{"text":"Enter the MongoDB sign-in","level":4},{"text":"MongoDB needs a look","level":2}]
- controls in order
  proto: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"combobox","name":"Use a saved connection","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"option","name":"Type a new connection","disabled":false,"expanded":null,"checked":null,"selected":true},{"role":"option","name":"Local MongoDB","disabled":false,"expand
  built: [{"role":"button","name":"Close","disabled":false,"expanded":null,"checked":null,"selected":null},{"role":"button","name":"What is MongoDB?","disabled":false,"expanded":false,"checked":null,"selected":null},{"role":"textbox","name":"User name","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"textbox","name":"Password","disabled":false,"expanded":null,"checked":false,"selected":null},{"role":"checkbox","name":"Show password","disabled":false,"expanded":null,"checked":fal
- form fields
  proto: [{"label":"Use a saved connection","type":"select","required":false,"readonly":false,"placeholder":"","invalid":null,"options":[{"name":"Type a new connection","disabled":false,"selected":true},{"name":"Local MongoDB","disabled":false,"selected":false},{"name":"Orders database (password saved)","disabled":false,"selected":false},{"name":"Staging cluster (password saved)","disabled":false,"selected":false}]},{"label":"Connection address","type":"text","required":false,"readonly":false,"placeholde
  built: [{"label":"User name","type":"text","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Password","type":"password","required":false,"readonly":false,"placeholder":"","invalid":null},{"label":"Show password","type":"checkbox","required":false,"readonly":false,"placeholder":"","invalid":null}]
- visible text lines
  proto: ["×","web","This PC","MongoDB","Refused","?","MongoDB refused the saved login.","Use a saved connection","This is now a new connection.","Connection address","For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.","Encryption and server trust","Choose On unless your MongoDB uses its own certificate. Ask whoever runs it.","User name (optional)","Password (optional)","The saved password is not used. Type one if it is needed.","Show password
  built: ["×","web","This PC","MongoDB","Refused","?","Step 1","Enter the MongoDB sign-in","MongoDB refused the saved login.","Type the user name and password MongoDB expects.","User name","Password","Ask whoever runs MongoDB for the recorder’s password.","Show password","This could also be the wrong address or port. Change the whole connection to fix it.","Save and check","Change the whole connection","Back","1 of 1","MongoDB needs a look","MongoDB refused the recorder’s password. Press Save and check."
- nested scroll areas
  proto: 1
  built: 
