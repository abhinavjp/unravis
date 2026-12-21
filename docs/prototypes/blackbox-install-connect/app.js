/* The single copy table. SPEC.md section 4 is generated from this object (mkspec.cjs). Strings marked [real] are the app's own words (web/src/lib/copy). */
const C={
'head.eyebrow':'New Blackbox',/*[real]*/
'step.sql.title':'SQL Server figures',/*[real]*/
'step.sql.lead':'Recorded on its own if SQL Server runs on this PC. A connection records more.',/*changed*/
'step.review.title':'Check it, then finish',/*[real]*/'step.review.lead':'Nothing has been saved or installed yet. Use Change on any card to go back.',/*[real]*/
'leave.title':'Leave without placing it?','leave.body':'Nothing has been saved yet. If you leave, the answers you gave are lost.','leave.keepGoing':'Keep going','leave.leave':'Leave','footer.back':'Back','footer.next':'Next','footer.useDefaults':'Skip to review with recommended settings','footer.nothingSaved':'Nothing is saved or installed until the last step','footer.placePc':'Place on this PC','footer.placing':'Placing it','footer.done':'Done',/*[real]*/
'where.pcTitle':'On this PC',/*[real]*/
sqlGloss:'Counters are numbers Windows keeps about SQL Server. Checks are questions the recorder asks it. Load is the extra work it puts on the server: Light is hardly noticed, Heavier can be felt on a busy server.',startHead:'Starting point',chooseHead:'Choose what to record',chooseStub:'Unchanged: the list of counters and checks, as in the app.',profSum:'Standard set. 13 of 13 Windows counters. 7 always-on checks. 0 extra checks. Load: Light. Change any setting and this becomes Custom.',rvBasics:'Basics',rvRuns:'Runs',rvConn:'Connection',rvStart:'Starting point',sqlHead:'SQL Server connection (optional)',sumNone:'Not set. The recorder uses SQL Server on this PC.',sumFar:'Not set yet. Type the server name.',sumTyped:'Not checked yet',sumOk:'Works',sumBad:'Needs attention',mSumNone:'Not set',whereLegendNote:'',whereLegend:'Where is SQL Server?',wHere:'On this PC',wFar:'On another computer',
modeLegend:'How do you want to enter it?',typeIt:'Type the details',pasteIt:'Paste a connection string',
pasteLabel:'Connection string',readIt:'Read it into the boxes',
sqlPh:'Server=your-server,1433;User Id=your-user;Password=...   (example, not real)',
mongoPh:'mongodb://your-user:...@your-host:27017/?authSource=admin   (example, not real)',
serverLabel:'Server name',serverPh:'your-server or your-server\\instance',portLabel:'Port (this PC only)',portPh:'1433',
authLegend:'Sign in with',authWin:'Windows sign-in',authSql:'SQL login',
winNoteHere:'Signs in as NT SERVICE\\UnravisBlackboxSql. No password.',
winNoteFar:'Another computer needs a SQL login. The Windows sign-in works only on this PC.',
userLabel:'User name',pwLabel:'Password',
tlsAlways:'Always encrypted.',more:'More options',
certMode:'How to check the server certificate',cm0:'Use this PC\u2019s trusted certificates',cm1:'Match one certificate file (PEM)',cm2:'Use my company\u2019s CA file (PEM)',
pemLabel:'Path of the PEM file on this PC',hostCertLabel:'Name on the certificate (CA file only)',
trustLabel:'Do not check the server certificate (not safe)',trustOff:'Skipping the certificate check needs a SQL login and no certificate file.',
trustWarnFar:(s)=>'Anyone on the network between this PC and '+s+' could read the login. Use this only on a network you trust.',trustWarnHere:'The certificate is not checked. Use this only if this PC is the server.',
revTrust:(s)=>'Certificate not checked for '+s+'. Anyone on the network could read the login.',
certExclusive:'Use a certificate file, never a key file. A single certificate and a CA file cannot be combined.',
remoteSql:'This server is another computer. The login is sent over the network, so its certificate should be trusted by this PC.',
scopeHead:'What is recorded?',scopeSql:'Health numbers and database names for the whole server. No table data. The database you sign in to does not limit this.',
scopeMongo:'Server health, database names and profiler counts for the whole server. No documents. The sign-in database only says where the user was created. There is no per-database choice.',
test:'Check connection',mtest:'Check connection',testNote:'A test saves nothing.',
testing:'Testing the connection\u2026',notTested:'Not tested',connected:'Connected',failed:'Failed',
okSql:'Connected. Nothing was saved.',okMongo:'Connected. 4 databases found. Nothing was saved.',
pwTitle:'The login was refused',pwSql:'Check the user name and password.',pwWin:'Ask your IT person to allow the recorder\u2019s Windows account on SQL Server.',pwMongo:'Check the user name, the password and the sign-in database.',
downTitle:'Cannot reach the server',down:'Is the name right? Is the port right? Is the server on? Then test again.',
certTitle:'This PC cannot confirm the server is the real one',cert:'The server\u2019s certificate (its ID card) is not trusted. Nothing was read. Ask your IT team for the certificate file, then choose a certificate option.',showCert:'Fix this in More options',showMCert:'Fix this in the Encryption box',
needServer:'Type the server name first.',needAddr:'Type the address first.',needLogin:'Type the user name and the password.',needAccept:'This address is another computer. Tick \u201cYes, use this other computer\u2019s address\u201d to continue.',
looksFar:'This name looks like another computer. Choose On another computer.',
badString:'This is not a connection string. Example: Server=your-server;User Id=your-user',badUri:'This is not a mongodb:// address. Example: mongodb://your-host:27017',emptyAddr:'The address is empty. Type host:port.',
srvNo:'mongodb+srv:// is not supported. Type the host and port yourself.',
readHead:'Used:',ignoredHead:'Not used:',blockedHead:'Ignored to keep you safe:',
pwNever:'Password: never copied. Type it below.',dbIgnored:'Database: the recorder reads the whole server.',
encNo:'You asked for no encryption. Unravis always encrypts, so this was ignored.',sspiFar:'Windows sign-in: not possible for another computer. Use a SQL login.',
trustTicked:'Warning: the server is not verified. Anyone on the network could pretend to be it. Change this in More options.',unreadPaste:'You pasted text but did not read it. Press Read it into the boxes first, or press Next to go on without it.',failedGo:'This connection did not work. Fix it and press Check connection, or press Next to go on without it.',waitTest:'Checking now. Please wait.',pasteFirst:'Paste your connection string first.',trustBlocked:'Skipping the certificate check needs a SQL login.',
moreHosts:'Other hosts are not used: the recorder reads one address.',mechNo:'Only a user name and password (SCRAM) work. Other sign-in methods are not supported.',defaultTag:'(default)',
mongoHead:'MongoDB (optional)',mongoLead:'The recorder reads one MongoDB address.',
mAddrLabel:'Address (host:port)',mAuthLabel:'Sign-in database',mEncLabel:'Encryption',
me0:'Off (no TLS)',me1:'On, trust this PC\u2019s certificates',me2:'On, trust only my CA file',me3:'On, certificate not checked (advanced)',
mCaLabel:'Path of the CA file (PEM) on this PC',
mInsecure:'The certificate is not checked. Anyone on the network could pretend to be this server. Use it only on a network you trust.',
mRemote:'This address is another computer. Unravis will keep using exactly this address.',mAccept:'Yes, use this other computer\u2019s address',
profLegend:'What to collect over the connection',recommended:'Recommended',
'sql.profileStandard':'Standard: usual health figures','sql.profileEverything':'Everything: all the safe figures','sql.profileDeep':'Deep: everything, plus heavier checks',
pStdD:'Light load.',pAllD:'Every counter and check. Can be felt on a busy server.',pDeepD:'Heaviest load.',
notYet:'This connection is not tested. Press Check connection, or press Next to go on without it.',
change:'Change',rvName:'Name',rvWhere:'Where',rvNone:'No connection added. Only the figures Windows keeps are recorded.',rvNoneMongo:'No connection added.',
uac:'Windows asks once for administrator approval, only when you press the last button.',
placed:'web-a is placed and recording. The first sample arrives in about 15 seconds.',
adminTitle:'Administrator approval is needed',adminText:'Windows did not let us install. Nothing was installed. Press Place on this PC again and choose Yes when Windows asks.',
stubText:(n)=>n+': this step is unchanged from the app.'
};
const STEPS=['Name','Where','Record','SQL','Watch','Keep','Folder','Review'];
const S={cur:3,max:7,res:'ok',inst:'ok',where:'here',mode:'fields',auth:'win',mmode:'fields',prof:'standard',sqlOk:false,sqlFail:false,mOk:false,skipWarned:false,placed:false};
const $=id=>document.getElementById(id);
document.querySelectorAll('[data-c]').forEach(e=>{const v=C[e.dataset.c];if(typeof v==='string')e.textContent=v});
$('cs').placeholder=C.sqlPh;$('mcs').placeholder=C.mongoPh;$('server').placeholder=C.serverPh;$('port').placeholder='1433';$('u').placeholder='your-user';$('p').placeholder='Type it here. It is never shown.';$('mu').placeholder='your-user';$('mp').placeholder='Type it here. It is never shown.';$('pem').placeholder='C:\\certs\\server.pem';$('hcert').placeholder='your-server.example.com';$('maddr').placeholder='localhost:27017';$('mauth').placeholder='admin';$('mca').placeholder='C:\\certs\\ca.pem';
[[ 'certmode',[C.cm0,C.cm1,C.cm2] ],[ 'menc',[C.me0,C.me1,C.me2,C.me3] ]].forEach(([id,o])=>{$(id).innerHTML=o.map(x=>'<option>'+x+'</option>').join('')});
function seg(id,group,opts){$(id).innerHTML=opts.map(([v,l])=>'<label><input type="radio" name="'+group+'" value="'+v+'" data-g="'+group+'"><span>'+l+'</span></label>').join('')}
seg('seg-where','where',[['here',C.wHere],['far',C.wFar]]);seg('seg-mode','mode',[['fields',C.typeIt],['paste',C.pasteIt]]);seg('seg-auth','auth',[['win',C.authWin],['sql',C.authSql]]);seg('seg-mmode','mmode',[['fields',C.typeIt],['paste',C.pasteIt]]);
$('profile').innerHTML='<div class="sp"><fieldset class="options four">'+[['standard','Standard','The 13 Windows counters and the 7 always-on checks.'],['everything','Everything','Adds 15 extra checks, all read only.'],['deep','Deep','Everything, plus the heaviest queries.'],['custom','Custom','Tick the counters and checks you want.']].map(([v,n,t])=>'<label class="option"><span class="top"><input type="radio" name="prof" value="'+v+'" data-g="prof"> <b>'+n+'</b></span><small>'+t+'</small></label>').join('')+'</fieldset></div>';$('profsum').textContent=C.profSum;
function chip(el,cls,txt){el.className='chip '+cls;el.textContent=txt;el.style.borderColor=cls==='ok'?'var(--tone-ok)':cls==='bad'?'var(--bad)':''}
function railDraw(){$('rail').innerHTML=STEPS.map((s,i)=>'<li class="'+(i<S.cur?'past':'')+' '+(i===S.cur?'current':'')+'"><button type="button" '+(i>S.max?'disabled':'')+' data-rail="'+i+'" aria-label="'+s+', step '+(i+1)+'"'+(i===S.cur?' aria-current="step"':'')+'><span class="dot" aria-hidden="true">'+(i<S.cur?'\u2713':i+1)+'</span><span class="label">'+s+'</span></button></li>').join('')}
function remoteAddr(a){return a&&!/^(localhost|127\.0\.0\.1|\[::1\])(:\d+)?$/i.test(a.trim())}
function hasConn(){return !!($('server').value||$('u').value||$('maddr').value||$('mu').value)}
function show(i){S.cur=i;S.max=Math.max(S.max,i);const sql=i===3,rev=i===7;['st-stub','st-sql','st-review','st-result'].forEach(x=>$(x).classList.add('hide'));
 $(sql?'st-sql':rev?'st-review':'st-stub').classList.remove('hide');
 $('eyebrow').textContent=C['head.eyebrow']+' \u00b7 step '+(i+1)+' of 8';
 $('ttl').textContent=sql?C['step.sql.title']:rev?C['step.review.title']:STEPS[i];$('lead').textContent=sql?C['step.sql.lead']:rev?C['step.review.lead']:'';
 if(!sql&&!rev)$('st-stub').textContent=C.stubText(STEPS[i]);
 if(rev)review();foot();railDraw()}
function foot(){const f=$('foot');const rev=S.cur===7;
 if(S.placed){f.innerHTML='<span class="spacer"></span><button type="button" class="primary-button" data-primary id="done">'+C['footer.done']+'</button>';return}
 f.innerHTML=(S.cur>0?'<button type="button" class="secondary-button" id="back">'+C['footer.back']+'</button>':'')+'<span class="spacer"></span>'+(!rev?'<button type="button" class="quiet-button" id="defaults">'+C['footer.useDefaults']+'</button>':'')+'<p class="saved-note calm">'+C['footer.nothingSaved']+'</p><button type="button" class="primary-button" data-primary id="next">'+(rev?C['footer.placePc']:C['footer.next'])+'</button>'}
function review(){const far=S.where==='far';const sv=$('server').value.trim();const mo=S.mOk;
 $('rvsql').textContent=hasSql()?(far?'On another computer: ':'On this PC: ')+sv+((!far&&$('port').value.trim()&&!/,/.test(sv))?', port '+$('port').value.trim():'')+(S.auth==='sql'||far?', SQL login '+($('u').value||'(user)'):', Windows sign-in')+(S.sqlOk?'. Checked: works.':S.sqlFail?'. Last check failed.':'. Not checked.'):((S.mode==='paste'&&$('cs').value.trim())?'Not added: the pasted text was not read.':$('u').value?'Not added: the server name is missing.':C.rvNone);$('rvprof').textContent={standard:'Standard',everything:'Everything',deep:'Deep',custom:'Custom'}[S.prof];
 const tr=hasSql()&&$('trust').checked&&!$('trustrow').classList.contains('hide');$('rvtrust').classList.toggle('hide',!tr);$('rvtrust').textContent=tr?C.revTrust((sv||'this server').replace(/,\d+$/,'')):'';
 { const ma=$('maddr').value.trim();$('rvmongo').textContent=ma?ma+'. Sign-in database '+($('mauth').value||'admin')+'. '+$('menc').selectedOptions[0].textContent+'. '+(S.mOk?'Checked: works.':'Not checked.')+(remoteAddr(ma)&&/no tls|off/i.test($('menc').selectedOptions[0].textContent)?' Not encrypted: anyone on the network could read what is sent.':'')+(remoteAddr(ma)&&$('menc').selectedIndex===3?' Certificate not checked: anyone on the network could pretend to be this server.':''):((S.mmode==='paste'&&$('mcs').value.trim())?'Not added: the pasted text was not read.':$('mu').value?'Not added: the address is missing.':C.rvNoneMongo) }}
function hasSql(){return !!$('server').value.trim()}
function sync(){
 const far=S.where==='far',paste=S.mode==='paste';if(far)S.auth='sql';
 document.querySelectorAll('input[data-g]').forEach(r=>{r.checked=S[r.dataset.g]===r.value;r.closest('label').classList.toggle('chosen',r.checked)});
 document.querySelector('input[data-g=auth][value=win]').disabled=far;document.querySelector('input[data-g=auth][value=win]').closest('label').classList.toggle('unavailable',far);
 const sqlLogin=S.auth==='sql';
 $('paste').classList.toggle('hide',!paste);$('fields').classList.toggle('hide',paste);$('portwrap').classList.toggle('hide',far);$('remotewarn').classList.toggle('hide',!far||S.sqlOk);
 $('sqllogin').classList.toggle('hide',!sqlLogin);$('winnote').textContent=far?C.winNoteFar:C.winNoteHere;$('winnote').classList.toggle('hide',sqlLogin&&!far);
 const anchor=$('certmode').selectedIndex!==0;const canTrust=sqlLogin&&!anchor;$('trustrow').classList.toggle('hide',!canTrust);$('trustoff').textContent=C.trustOff;$('trustoff').classList.toggle('hide',canTrust);if(!canTrust)$('trust').checked=false;
 const tw=$('trustwarn');tw.classList.toggle('hide',!$('trust').checked);tw.textContent=far?C.trustWarnFar(($('server').value.trim()||'this server').replace(/,\d+$/,'')):C.trustWarnHere;
 $('pem').closest('.two').classList.toggle('hide',!anchor);$('hcert').closest('.field').classList.toggle('hide',$('certmode').selectedIndex!==2);$('pem').disabled=!anchor;$('hcert').disabled=$('certmode').selectedIndex!==2;
 $('mpaste').classList.toggle('hide',S.mmode!=='paste');$('mfields').classList.toggle('hide',S.mmode==='paste');
 const me=$('menc').selectedIndex;$('mcawrap').classList.toggle('hide',me!==2);$('minsecure').classList.toggle('hide',me!==3);$('mremote').classList.toggle('hide',!remoteAddr($('maddr').value));
 const sv=$('server').value.trim();$('serverhint').textContent=C.looksFar;$('serverhint').classList.toggle('hide',!(S.where==='here'&&sv&&!/^(\.|\(local\)|localhost|127\.0\.0\.1)(\\.*)?(,\d+)?$/i.test(sv)));
 (function(){const sv=$('server').value.trim()||$('cs').value.trim();const t=S.sqlOk?C.sumOk:(S.sqlFail?C.sumBad:(sv?C.sumTyped:(far?C.sumFar:C.sumNone)));$('sqlsum').textContent=t;$('sqlsum').dataset.k=S.sqlOk?'ok':(S.sqlFail?'bad':'');const ma=$('maddr').value.trim()||$('mcs').value.trim();$('mongosum').textContent=S.mOk?C.sumOk:(S.mFail?C.sumBad:(ma?C.sumTyped:C.mSumNone));$('mongosum').dataset.k=S.mOk?'ok':'';const ok=''+far+paste+S.sqlFail;if(S._o!==ok){S._o=ok;if(far||paste||S.sqlFail)$('sqlconn').open=true}})();chip($('sqlchip'),S.sqlOk?'ok':(S.sqlFail?'bad':''),S.sqlOk?C.connected:(S.sqlFail?C.failed:C.notTested));chip($('mchip'),S.mOk?'ok':(S.mFail?'bad':''),S.mOk?C.connected:(S.mFail?C.failed:C.notTested))}
function result(el,tone,title,body,extra){const f=el.id==='sqlres'?$('server'):$('maddr');title=String(title).replace(/^([\u2713\u2715!])\s*/,'<span aria-hidden="true">$1</span> ');if(f)f.setAttribute('aria-describedby',(f.id==='server'?'serverhint ':'')+el.id);el.className='box '+tone;el.setAttribute('role',(tone==='ok'||tone==='')?'status':'alert');el.setAttribute('aria-live',(tone==='ok'||tone==='')?'polite':'assertive');el.innerHTML='<span><b>'+title+'</b> '+body+(extra||'')+'</span>'}
function mark(kind,r){const sec=kind==='sql'?$('sqlconn'):$('mongo');sec.querySelectorAll('[aria-invalid]').forEach(x=>x.removeAttribute('aria-invalid'));const ids=r==='pw'?(kind==='sql'?['u','p']:['mu','mp']):r==='cert'?[kind==='sql'?'certmode':'menc']:r==='down'?[kind==='sql'?'server':'maddr']:[];ids.forEach(i=>{$(i).setAttribute('aria-invalid','true');const rid=kind==='sql'?'sqlres':'mres';const cur=($(i).getAttribute('aria-describedby')||'').split(' ').filter(Boolean);if(!cur.includes(rid))cur.push(rid);$(i).setAttribute('aria-describedby',cur.join(' '))})}
function fakeTest(btn,el,kind){const old=btn.textContent;btn.setAttribute('aria-disabled','true');btn.textContent=C.testing;result(el,'',C.testing,'');
 {const sw=document.getElementById('skipwarn');if(sw)sw.remove();S.skipWarned=false;if(kind==='sql')S.sqlFail=false;else S.mFail=false;(kind==='sql'?$('sqlconn'):$('mongo')).querySelectorAll('[aria-invalid]').forEach(x=>x.removeAttribute('aria-invalid'));sync()}const tk='tv'+kind;const tv=S[tk]||0;S.testing=(S.testing||0)+1;setTimeout(()=>{S.testing=Math.max(0,S.testing-1);{const sw=document.getElementById('skipwarn');if(sw)sw.remove()}btn.removeAttribute('aria-disabled');btn.textContent=old;if((S[tk]||0)!==tv){el.classList.add('hide');sync();return}if($('leave').classList.contains('hide'))btn.focus({preventScroll:true});const r=S.res;
  if(r==='ok'){result(el,'ok','\u2713',kind==='sql'?C.okSql:C.okMongo);if(kind==='sql'){S.sqlOk=true;S.sqlFail=false}else{S.mOk=true;S.mFail=false}}
  else{if(kind==='sql'){S.sqlOk=false;S.sqlFail=true}else{S.mOk=false;S.mFail=true;$('mongo').open=true}
   if(r==='pw')result(el,'bad','\u2715 '+C.pwTitle+'.',kind==='sql'?(S.auth==='sql'?C.pwSql:C.pwWin):C.pwMongo);
   if(r==='down')result(el,'bad','\u2715 '+C.downTitle+'.',C.down);
   if(r==='cert')result(el,'warn','! '+C.certTitle+'.',C.cert,' <button type="button" class="quiet-button" id="'+(kind==='sql'?'showcert':'showmcert')+'">'+(kind==='sql'?C.showCert:C.showMCert)+'</button>')}
  sync();mark(kind,r);el.scrollIntoView({block:'nearest'})},900)}
const E=s=>String(s).replace(/[&<>"']/g,c=>'&#'+c.charCodeAt(0)+';');
function readout(el,rd,ig,no){const wr=rd.filter(x=>/^Warning:/.test(x));rd=rd.filter(x=>!/^Warning:/.test(x));rd=rd.map(E);ig=ig.map(E);no=no.map(E);el.innerHTML='<span><b>'+C.readHead+'</b> '+rd.join(', ')+'.</span>'+(ig.length?'<span class="ig"><b>'+C.ignoredHead+'</b> '+ig.join(' ')+'</span>':'')+(wr.length?'<span class="no"><b>'+E(wr[0].split(':')[0]+':')+'</b> '+E(wr[0].replace(/^Warning:\s*/,''))+'</span>':'')+(no.length?'<span class="no"><b>'+C.blockedHead+'</b> '+no.join(' ')+'</span>':'');el.classList.remove('hide')}
function parseSql(){$('sqlres').classList.add('hide');S.sqlOk=false;S.sqlFail=false;
 const cs=$('cs'),m=$('fillmsg');cs.removeAttribute('aria-invalid');const kv={};cs.value.split(';').forEach(p=>{const k=p.indexOf('=');if(k>0)kv[p.slice(0,k).trim().toLowerCase()]=p.slice(k+1).trim()});
 let srv=kv['server']||kv['data source'];if(!srv){m.textContent=C.badString;cs.setAttribute('aria-invalid','true');return}
 m.textContent='';srv=srv.replace(/^(tcp|lpc):/i,'');let host=srv,port='';const c=srv.indexOf(',');if(c>0){host=srv.slice(0,c);port=srv.slice(c+1)}
 const local=/^(\.|\(local\)|localhost|127\.0\.0\.1)(\\.*)?$/i.test(host);S.where=local?'here':'far';const rd=[],ig=[],no=[];
 $('server').value=local?host:srv;rd.push('server '+(local?host:srv));if(local&&port){$('port').value=port;rd.push('port '+port)}
 const sspi=/^(sspi|true|yes)$/i.test(kv['integrated security']||kv['trusted_connection']||'');const u=kv['user id']||kv['uid']||kv['user'];
 if(u){S.auth='sql';$('u').value=u;rd.push('SQL login '+u)}else if(sspi&&local){S.auth='win';rd.push('Windows sign-in')}else if(sspi){S.auth='sql';no.push(C.sspiFar)}else{S.auth=local?'win':'sql';rd.push(local?'Windows sign-in':'SQL login needed')}
 if(/^(false|no|optional)$/i.test(kv['encrypt']||''))no.push(C.encNo);
 let tick=false;if(/^(true|yes)$/i.test(kv['trustservercertificate']||'')){if(S.auth==='sql'){tick=true;rd.push(C.trustTicked)}else no.push(C.trustBlocked)}
 if(kv['password']||kv['pwd'])ig.push(C.pwNever);['database','initial catalog'].forEach(k=>{if(kv[k])ig.push(C.dbIgnored)});
 const known=['server','data source','user id','uid','user','encrypt','trustservercertificate','password','pwd','database','initial catalog','integrated security','trusted_connection'];
 const other=Object.keys(kv).filter(k=>!known.includes(k));if(other.length)ig.push(other.join(', ')+': not used.');
 cs.value='';S.mode='fields';sync();if(tick){$('trust').checked=true;$('sqlmore').open=true;sync()}readout($('readnote'),rd,ig,no);if(S.auth==='sql'){$('fillmsg').textContent='Type the password in the box below.'}$('readnote').setAttribute('tabindex','-1');$('readnote').focus()}
function parseMongo(){$('mres').classList.add('hide');S.mOk=false;
 const v0=$('mcs').value.trim(),mm=$('mfillmsg');let U=null,extra=[];const mh=v0.match(/^(mongodb(?:\+srv)?):\/\/([^\/?]*)/i);let v=v0;
 if(mh){const hp=mh[2].slice(mh[2].lastIndexOf('@')+1);const hs=hp.split(',');if(hs.length>1){extra=hs.slice(1);v=v0.replace(hp,hs[0])}}try{U=new URL(v)}catch(x){U=null}
 if(U&&!U.host){mm.textContent=C.emptyAddr;$('mcs').setAttribute('aria-invalid','true');return}
 if(!U||!/^mongodb(\+srv)?:$/.test(U.protocol)){mm.textContent=C.badUri;$('mcs').setAttribute('aria-invalid','true');return}
 if(U.protocol==='mongodb+srv:'){mm.textContent=C.srvNo;return}
 mm.textContent='';$('mcs').removeAttribute('aria-invalid');const rd=[],ig=[],no=[];const P=U.searchParams;
 $('maddr').value=U.host;rd.push('address '+U.host);const au=P.get('authSource')||'admin';$('mauth').value=au;rd.push('sign-in database '+au+(P.get('authSource')?'':' '+C.defaultTag));
 if(extra.length)ig.push(C.moreHosts+' ('+extra.join(', ')+')');const mech=P.get('authMechanism');if(mech&&!/^SCRAM/i.test(mech))no.push('authMechanism='+mech+': '+C.mechNo);
 if(U.username){$('mu').value=decodeURIComponent(U.username);rd.push('user name '+decodeURIComponent(U.username))}if(U.password)ig.push(C.pwNever);
 const tls=(P.get('tls')||P.get('ssl')||'').toLowerCase(),insec=/^true$/i.test(P.get('tlsInsecure')||P.get('tlsAllowInvalidCertificates')||''),ca=P.get('tlsCAFile');const me=$('menc');
 if(insec){me.selectedIndex=3;rd.push('encryption on, certificate not checked (see the warning)')}else if(ca){me.selectedIndex=2;$('mca').value=ca;rd.push('encryption on, with your CA file')}
 else if(tls==='true'){me.selectedIndex=1;rd.push('encryption on, this PC\u2019s certificates')}else if(tls==='false'){me.selectedIndex=0;rd.push('encryption off')}else{me.selectedIndex=0;rd.push('encryption off (the string did not ask for it)')}
 if(U.pathname.length>1)ig.push('Default database /'+U.pathname.slice(1)+': the recorder reads the whole server.');
 ['directConnection','replicaSet'].forEach(k=>{if(P.has(k))ig.push(k+'='+P.get(k)+': the recorder uses this one address.')});
 const known=['authmechanism','authsource','tls','ssl','tlsinsecure','tlsallowinvalidcertificates','tlscafile','directconnection','replicaset'];P.forEach((val,k)=>{if(!known.includes(k.toLowerCase()))ig.push(k+'='+val+': not used.')});
 $('mcs').value='';S.mmode='fields';sync();readout($('mreadnote'),rd,ig,no);$('mreadnote').setAttribute('tabindex','-1');$('mreadnote').focus()}
document.addEventListener('input',()=>{S.skipWarned=false;const w=document.getElementById('skipwarn');if(w)w.remove()},true);
function warnNext(m){const w=$('skipwarn')||(()=>{const p=document.createElement('p');p.id='skipwarn';p.className='inline-warn';p.setAttribute('role','status');$('st-sql').querySelector('.conns').after(p);return p})();w.textContent=m;w.scrollIntoView({block:'nearest'})}
function next(){if(S.testing){warnNext(C.waitTest);return}
 if(S.cur===3&&!S.skipWarned){let m='';if((S.mode==='paste'&&$('cs').value.trim())||(S.mmode==='paste'&&$('mcs').value.trim()))m=C.unreadPaste;else if(hasConn()&&((hasSql()&&!S.sqlOk)||($('maddr').value.trim()&&!S.mOk)||(!hasSql()&&!$('maddr').value.trim())))m=S.sqlFail?C.failedGo:C.notYet;if(m){S.skipWarned=true;warnNext(m);return}}
 if(S.cur<7){show(S.cur+1);return}place()}
function place(){if(S.placing)return;S.placing=true;const b=$('next');b.setAttribute('aria-disabled','true');b.textContent=C['footer.placing'];
 setTimeout(()=>{S.placing=false;$('leave').classList.add('hide');S.placed=true;if(S.inst==='ok')['st-stub','st-sql','st-review'].forEach(x=>$(x).classList.add('hide'));$('st-result').classList.remove('hide');
  if(S.inst==='ok'){$('ttl').textContent='Placed';$('lead').textContent='';$('resline').innerHTML='<span aria-hidden="true">\u2713</span> '+E(C.placed)+' '+((hasSql()||$('maddr').value.trim())?'Your connection details are in use.':'No SQL Server or MongoDB connection was added.')+' Press Done, then open the Blackbox list to watch it.';S.cur=8;railDraw();document.querySelectorAll('[data-rail]').forEach(x=>{x.disabled=true});$('resbox').classList.add('hide');$('eyebrow').textContent=''}
  else{S.placed=false;$('st-result').classList.remove('hide');$('resline').textContent='';$('resbox').classList.remove('hide');$('restitle').textContent=C.adminTitle;$('restext').textContent=C.adminText;b.removeAttribute('aria-disabled');b.textContent=C['footer.placePc'];$('st-review').before($('st-result'));$('resbox').setAttribute('role','alert');$('resbox').setAttribute('tabindex','-1');document.querySelector('.shell-body').scrollTo(0,0);$('resbox').focus()}
  foot();const t=$('ttl');t.setAttribute('tabindex','-1');if(S.inst==='ok')t.focus({preventScroll:true})},1000)}
document.addEventListener('click',e=>{const t=e.target.closest('button');if(!t)return;if(e.detail>1&&['next','back','defaults'].includes(t.id))return;if(S.placed&&(t.dataset.rail||t.dataset.goto))return;if((S.placing||S.testing)&&(t.dataset.rail||t.dataset.goto||['back','defaults'].includes(t.id))){if(S.testing)warnNext(C.waitTest);return}if(S.placing&&t.classList.contains('x'))return;
 if(t.classList.contains('x')){if(S.placed){location.reload();return}S.lf=t;$('leave').classList.remove('hide');$('keep').focus();return}if(t.id==='keep'){$('leave').classList.add('hide');(S.lf||document.querySelector('.pop .x')).focus();return}if(t.id==='leaveb'){$('leave').classList.add('hide');location.reload();return}
 if(t.dataset.pg){S[t.dataset.pg]=t.dataset.v;document.querySelectorAll('.proto [data-pg="'+t.dataset.pg+'"]').forEach(b=>b.setAttribute('aria-pressed',b===t));return}
 if(t.dataset.rail){show(+t.dataset.rail);return}if(t.dataset.goto){show(+t.dataset.goto);return}
 if(t.id==='done'){location.reload();return}if(t.id==='next'){next();return}if(t.id==='back'){show(S.cur-1);return}if(t.id==='defaults'){if(S.cur===3&&!S.skipWarned&&((S.mode==='paste'&&$('cs').value.trim())||(S.mmode==='paste'&&$('mcs').value.trim()))){S.skipWarned=true;warnNext(C.unreadPaste);return}show(7);return}
 if(t.id==='fill'){if(!$('cs').value.trim()){$('fillmsg').textContent=C.pasteFirst;return}try{parseSql()}catch(x){$('fillmsg').textContent='This text could not be read. Check it and try again.';$('readnote').classList.add('hide')}return}if(t.id==='mfill'){if(!$('mcs').value.trim()){$('mfillmsg').textContent=C.pasteFirst;return}try{parseMongo()}catch(x){$('mfillmsg').textContent='This text could not be read. Check it and try again.';$('mreadnote').classList.add('hide')}return}
 if(t.id==='showcert'){$('sqlmore').open=true;$('certmode').focus();return}if(t.id==='showmcert'){$('menc').focus();return}
 if((t.id==='test'||t.id==='mtest')&&t.getAttribute('aria-disabled')==='true')return;if(t.id==='test'){const r=$('sqlres');r.classList.remove('hide');if(S.mode==='paste'){result(r,'warn','!',C.pasteFirst+' Then press Read it into the boxes.');return}
  if(!$('server').value.trim()){$('server').setAttribute('aria-invalid','true');result(r,'warn','!',C.needServer);return}$('server').removeAttribute('aria-invalid');{const pt=$('port').value.trim();if(S.where==='here'&&pt&&!(/^\d+$/.test(pt)&&+pt>=1&&+pt<=65535)){$('port').setAttribute('aria-invalid','true');result(r,'warn','!','The port must be a number from 1 to 65535.');return}$('port').removeAttribute('aria-invalid')}
  if(S.auth==='sql'&&(!$('u').value.trim()||!$('p').value)){['u','p'].forEach(i=>{if(!$(i).value)$(i).setAttribute('aria-invalid','true')});result(r,'warn','!',C.needLogin);return}['u','p'].forEach(i=>$(i).removeAttribute('aria-invalid'));fakeTest(t,r,'sql');return}
 if(t.id==='mtest'){const r=$('mres');r.classList.remove('hide');if(S.mmode==='paste'){result(r,'warn','!',C.pasteFirst+' Then press Read it into the boxes.');return}
  if(!$('maddr').value.trim()){$('maddr').setAttribute('aria-invalid','true');result(r,'warn','!',C.needAddr);return}$('maddr').removeAttribute('aria-invalid');
  if(remoteAddr($('maddr').value)&&!$('maccept').checked){result(r,'warn','!',C.needAccept);return}fakeTest(t,r,'mongo');return}
});
document.addEventListener('keydown',e=>{if(e.key!=='Escape'||S.placed||S.placing)return;const L=$('leave');if(L.classList.contains('hide')){S.lf=document.activeElement;L.classList.remove('hide');$('keep').focus()}else{L.classList.add('hide');(S.lf&&S.lf!==document.body?S.lf:document.querySelector('.pop .x')).focus()}});
document.addEventListener('change',e=>{const g=e.target.dataset&&e.target.dataset.g;if(g){S[g]=e.target.value;if(g==='mode'||g==='where')$('sqlres').classList.add('hide')}sync()});
document.addEventListener('input',e=>{if(['maddr','server','trust','certmode','menc'].includes(e.target.id))sync()});
$('server').addEventListener('input',()=>{S.sqlOk=false});
show(3);sync();

;document.querySelectorAll("details.conn").forEach(d=>d.addEventListener("toggle",()=>{if(d.open)document.querySelectorAll("details.conn").forEach(o=>{if(o!==d&&o.open&&!(o.id==="sqlconn"&&(S.where==="far"||S.mode==="paste"||S.sqlFail)))o.open=false})}));
;document.querySelector('.conns').addEventListener('input',e=>{const k='tv'+(e.target.closest('#sqlconn')?'sql':'mongo');S[k]=(S[k]||0)+1;if(e.target.id==='maddr')$('maccept').checked=false;S.mFail=S.mFail&&!!e.target.closest('#sqlconn');const sql=!!e.target.closest('#sqlconn');if(sql){if(S.sqlOk||S.sqlFail){S.sqlOk=false;S.sqlFail=false;$('sqlres').classList.add('hide')}}else if(S.mOk){S.mOk=false;$('mres').classList.add('hide')}sync()});const clr=e=>{const s=e.target.closest('#sqlconn');(s||$('mongo')).querySelectorAll('[aria-invalid]').forEach(x=>x.removeAttribute('aria-invalid'));(s?$('sqlres'):$('mres')).classList.add('hide')};document.querySelector('.conns').addEventListener('input',clr);document.querySelector('.conns').addEventListener('change',e=>{clr(e);{const k='tv'+(e.target.closest('#sqlconn')?'sql':'mongo');S[k]=(S[k]||0)+1}if(!e.target.closest('#sqlconn'))S.mFail=false;if(e.target.closest('#sqlconn')){S.sqlOk=false;S.sqlFail=false}else S.mOk=false;sync()});
;(function(){const o=show;window.show=function(i){o(i);S.skipWarned=false;const sw=document.getElementById('skipwarn');if(sw)sw.remove();const s=document.querySelector('.shell-body');if(s)s.scrollTo(0,0);if(window.__shown){const t=$('ttl');t.setAttribute('tabindex','-1');t.focus({preventScroll:true})}window.__shown=true}})();
;$('server').setAttribute('aria-describedby','serverhint');$('trust').setAttribute('aria-describedby','trustwarn');['sqlres','mres'].forEach(i=>$(i).setAttribute('aria-live','assertive'));
window.__shown=true;
;document.querySelectorAll('#st-review [data-goto]').forEach((b,i)=>b.setAttribute('aria-label','Change '+['Basics','SQL Server','MongoDB'][i]));