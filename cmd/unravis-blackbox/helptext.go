package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// helpGroup is one heading of the usage text and the verbs listed under it, in order.
type helpGroup struct {
	heading string
	verbs   []string
}

// helpGroups is the order of usageText. verbHelp holds the paragraph of each verb, so
// `help <verb>` and `<verb> --help` print the same words usageText shows.
var helpGroups = []helpGroup{
	{"Commands that change the service (run as administrator):", []string{"install", "start", "stop", "apply", "update", "remove", "install-sql", "enable-sql", "repair-service", "repair-sql-service", "sql-status", "sql-fetch-cert", "set-sql-login", "setup-sql", "clear-sql-login", "remove-sql", "changes-list", "changes-undo"}},
	{"Redis password and encryption (only when Redis on this machine asks for a password or needs TLS):", []string{"set-redis-password", "clear-redis-password", "set-redis-tls", "redis-status"}},
	{"Mongo login (Mongo on this machine):", []string{"set-mongo-credentials", "clear-mongo-credentials", "mongo-status"}},
	{"Other commands:", []string{"config", "status", "doctor", "sql-revoke-script", "update-status", "bundle", "snapshot", "run", "vm-probe", "diag-probe", "capture", "security-names", "version"}},
}

var verbHelp = map[string]string{ //nolint:gosec // help prose about the read key, not a credential
	"install": `  install     Install and start the recorder as the UnravisBlackbox service.
              Windows is set to restart the service if it fails (after 5,
              15, then 60 seconds); doctor checks this. Prints the read key once. Options: --name --folder --port --bind
              Extra permissions that other accounts already have on the
              program folder are reported as warnings; nothing is changed or
              removed.`,
	"start": `  start       Start the service.`,
	"stop":  `  stop        Stop the service. The current run is closed cleanly.`,
	"apply": `  apply       Save the settings to the installed blackbox.json and restart
              the service. A stopped service keeps them for its next start.`,
	"update": `  update      Replace the installed recorder program with this one and
              restart the service if it was running. Settings, key and
              recordings are kept; the old program is kept as .old.`,
	"remove": `  remove      Stop and remove the service. The recordings stay.
              --delete-recordings --confirm-name <name>  also deletes them.`,
	"install-sql": `  install-sql Install the SQL service (UnravisBlackboxSql) under its own
              virtual account, STOPPED, then print the grant to run in SSMS.
              The Blackbox never runs the grant for you. After the grant,
              activate the service with enable-sql.
              Extra permissions that other accounts already have on the
              program folder or the settings folder are reported as warnings;
              nothing is changed or removed.`,
	"enable-sql": `  enable-sql  Activate the installed SQL service after the owner grant:
              confirms the installed settings and folder, clears the
              persisted off latch (owner-only), starts the service, and
              waits for it to write a reading (or fails with sample-wait
              so you can check the grant and run sql-status).
              Warnings about extra permissions on the settings folder are
              shown the same way and never stop the start.`,
	"changes-list": `  changes-list  For the Unravis screen: the list config history prints.
              Options: --json`,
	"changes-undo": `  changes-undo  For the Unravis screen: undo change number N, only while it
              is still the newest and the settings are as it left them.
              Options: --expect-seq <n> --confirm-query-text --json`,
	"repair-service": `  repair-service  Set the UnravisBlackbox service to start by itself with Windows and
              to restart after a failure. Changes nothing else and does not
              start or stop the service. Takes no options except --json.`,
	"repair-sql-service": `  repair-sql-service  The same for the UnravisBlackboxSql service. Takes no options
              except --json.`,
	"sql-status": `  sql-status  Read-only: say in plain words where SQL recording stands (not
              installed, needs the grant, working, turned off) and the one
              next step. Prints the grant text when that is the next step.
              Never connects to SQL and never starts anything. After a failed
              connect it also says why, in one word: connect, tls, login,
              timeout, query or other.`,
	"sql-fetch-cert": `  sql-fetch-cert  Read-only, this PC only, administrator only: read the public
              certificate the local SQL Server presents and save it as
              server.der in the SQL data folder. Prints its SHA-256, subject
              and expiry. No login, no password, no setting changed. Sends
              nothing to a program on the port that is not a Windows service
              or run under a service account (fetch-not-trusted). Then pin it with:
              config set probe.serverCertificate fetched`,
	"set-sql-login": `  set-sql-login   Save one SQL login (or a server on another machine) sealed
              inside the locked SQL folder. Reads {"server","user","password",
              "trustServerCertificate"} from --login-stdin, or from
              --login-file with --login-sha256 (Unravis). Never printed.`,
	"setup-sql": `  setup-sql   One call for the app: install the SQL service if needed, save the
              login (--login-file --login-sha256, or --login-handover <id>
              --keeper-pipe <name> to fetch a saved login from the key keeper)
              or use Windows sign-in (--windows-signin), and start it with
              --enable.`,
	"clear-sql-login": `  clear-sql-login  Remove the saved login; the SQL service goes back to
              Windows sign-in.`,
	"remove-sql": `  remove-sql  Stop and remove the SQL service, then print the revoke script.
              --confirm-name <name>  the Blackbox name, required.`,
	"sql-revoke-script": `  sql-revoke-script  Read-only: print the SQL revoke script, the same text remove-sql
              prints, for the owner to run in SSMS. Removes nothing and
              connects to nothing. Example: unravis-blackbox sql-revoke-script --json`,

	"set-redis-password": `  set-redis-password    Read the password from standard input, test it against
              Redis (this machine's, or the server given with --redis-address), and
              save it sealed for this machine. Never printed.
              Administrator only. Prompts for the password at the console when
              run without a credential source.
              --credential-stdin  standard input is JSON {"user","password"}
              --secret-handover <id> --keeper-pipe <name>  fetch both from the
              key keeper
              --app-pipe <name> --handover-nonce <word>  INTERNAL, set by Unravis
              on a PC with no key keeper: take the JSON from Unravis's one-time
              private pipe. Never with the key keeper flags. Do not use by hand.
              --redis-tls (-t) off|system|custom|insecure  Redis encryption (default off:
                  no TLS; a setting saved before stays as it is). system = TLS,
                  trust the certificates this machine trusts. custom = TLS, trust
                  only the CA file given with --redis-ca-file. insecure = TLS but
                  the certificate is NOT checked (use only on a network you trust).
              --redis-ca-file (-c) <path>  full path of the CA certificate (ca.pem) for
                  custom; never the server's key file. It must be an ordinary
                  file on a local disk of this machine (not on a network drive,
                  not itself a link, not a OneDrive online-only file): copy it
                  to a local folder such as C:\certs
              --redis-server-name (-n) <name>  required with system and custom: the name on
                  Redis's certificate (not localhost). Without --redis-address
                  the connection is to this machine (127.0.0.1)
              --redis-address (-a) <host:port>  a Redis on another server. Needs
                  --accept-remote and --redis-tls (off only when typed on purpose);
                  the server name defaults to the host. The address, encryption and
                  password are sealed together, so a different address needs the
                  password again. Off and insecure also pin the IPv4 address.
                  While another server is saved, a password without an address
                  is refused; -a 127.0.0.1:<port> goes back to this machine's.
              --accept-remote  accept the security warning for that server
              --no-password  that server asks for no password
              The password is never sent before the certificate was checked (unless
              insecure) and the program on the Redis port was checked.`,
	"clear-redis-password": `  clear-redis-password  Remove the saved password, and with it the address of a
              Redis on another server.`,
	"set-redis-tls": `  set-redis-tls  Save how the Blackbox connects to Redis on this machine when
              Redis needs TLS (tls-port), with or without a password. Tests it with
              one PING first (no password is sent), then saves it sealed.
              Administrator only. Example, a company CA:
              set-redis-tls --redis-tls custom --redis-ca-file C:\certs\ca.pem --redis-server-name uk-01-redis.example.co.uk
              --redis-tls off|system|custom|insecure  required (see set-redis-password)
              --redis-ca-file <path>, --redis-server-name <name>  as in set-redis-password
              A Redis on another server saves its encryption with its password:
              use set-redis-password for it, not this command.
              --skip-test  save without the PING test
              --clear  remove the saved setting (Redis is then reached without TLS)
              Short names for typing by hand: -t is --redis-tls, -c is --redis-ca-file,
              -n is --redis-server-name.`,
	"redis-status": `  redis-status  Read-only: say in plain words where Redis recording stands and
              the one next step. Prints the read-only user script (for
              redis-cli, run by the owner) when that is the next step. Never
              connects to Redis, never reads the password, starts nothing.`,

	"set-mongo-credentials": `  set-mongo-credentials  Read the user and password, test them against Mongo on
              this machine, and save them sealed for this PC. Administrator only.
              With no credential source, the console prompts for the user and
              password (the password is hidden).
              --credential-stdin  standard input is JSON {"user","password"}
              --secret-handover <id> --keeper-pipe <name>  fetch both from the
              key keeper
              --app-pipe <name> --handover-nonce <word>  INTERNAL, set by Unravis
              on a PC with no key keeper: take the login from Unravis's one-time
              private pipe instead. Never with the key keeper flags. Do not use
              by hand.
              --mongo-address <host:port>  required, no user or password
              --auth-db <name>  authentication database (admin when empty)
              --accept-wide  no longer needed; accepted for old scripts
              --accept-remote  accept the warning for another server and pin
                  this exact address. Off and Insecure also pin its IPv4
                  address. For a remote server, type --mongo-tls off explicitly
                  to allow a SCRAM exchange without encryption.
              --test-only  test the login without saving it
              --mongo-tls off|system|custom|insecure  Mongo encryption (default off:
                  no TLS). system = TLS, trust the certificates this machine
                  trusts. custom = TLS, trust only the CA file given with
                  --mongo-ca-file. insecure = TLS but the certificate is NOT
                  checked: use only on a network you trust.
              --mongo-ca-file <path>  full path of the CA certificate file (PEM),
                  only with --mongo-tls custom; read by this command (an
                  administrator action) and kept in the sealed login. It must
                  be an ordinary file on a local disk of this machine (not on a
                  network drive, not itself a link, not a OneDrive online-only
                  file): copy it to a local folder such as C:\certs
              Short names for typing by hand: -a is --mongo-address, -t is --mongo-tls,
              -c is --mongo-ca-file. Example from the console:
              set-mongo-credentials -a uk-01-mongo.example.co.uk:27017 -t custom -c C:\certs\ca.pem`,
	"clear-mongo-credentials": `  clear-mongo-credentials  Remove the saved login.`,
	"mongo-status": `  mongo-status  Read-only: say in plain words where Mongo recording stands and
              the one next step. Prints the read-only user script (for
              mongosh, run by the owner) when that is the next step. Never
              connects to Mongo, never reads the login, starts nothing.`,

	"config": `  config set  Change one collector (on, off, --every) or add or remove an extra
              counter. Checked, applied, watched for a minute, and rolled back
              by itself if the recorder is not healthy. Administrator only.
              Also: probe.port <1-65535|clear>, probe.instance <name|clear>
              and probe.serverCertificate <fetched|off> (the file sql-fetch-cert
              saved). A running SQL service is restarted so it takes effect.
              SQL settings: sql.profile <standard|everything|deep> (how many
              SQL checks run), sql.extras <add|remove> <check-id> (one more
              check), sql.queryText <on|off> (keep statement text; only
              with the deep profile), sql.queryStore <on|off> (read the
              heaviest plans of each database's Query Store: numbers only,
              no text and no database name. The recorder's login needs a
              user in each database it should read) and
              sql.objectNames <on|off> (deep profile only: also keep the name
              of the procedure or function each heavy statement belongs to).
              Examples: config set sql.profile everything
                        config set sql.extras add locks
                        config set sql.queryText on
                        config set sql.queryStore on
              History size: keep.days <1-365> (days kept; 30 on a Live host)
              and keep.maxGB <0.1-10000> (size cap in GB). The size cap wins
              if it fills first. Examples: config set keep.days 30
                                           config set keep.maxGB 3
  config validate <file>  Check a settings file. Changes nothing.
  config history          The last 20 changes. Says if the chain does not verify.
  config rollback         Put the settings from before the last change back.
  config show Print the settings in force and every collector with its id, what
              it reads, and whether it is on. Read-only: changes nothing.`,
	"status": `  status      Read-only: say in plain words what the recording folder holds
              (first and last sample, samples, files, bytes, gaps, free space),
              where SQL recording stands, and the state of the service. "running-late"
              means the newest sample in the newest file is older than a few
              intervals. Needs no read key and starts nothing.
              When the Unravis app is running on this PC and is restarting this
              recorder after a change, the first line says "Applying your change:
              the recorder is restarting (since HH:MM:SS)" and --json carries a
              restarting object. With no --folder given and the app not running,
              nothing extra is printed. When the recorder is stopped or not
              installed, the answer ends with a "Next:" line (and --json has a
              next field) saying what to do. If the service was deleted while
              still running, --json sets markedForDelete and "Next:" says to
              stop it with net stop and reinstall. When the recorder is stopped and
              the manifest records when the latest run ended, --json also
              carries stoppedAt and stoppedReason and the Next line names the
              time and reason. Options: --folder <dir> --json`,
	"doctor": `  doctor      Read-only: check every dependency of the recorder on this machine
              (elevation, services, recording, settings, SQL service/reader/port/record,
              Mongo, Redis, program folder rights, leftovers) and print the real
              reason and ordered fix steps for anything not ok. Then, for each recorded
              collection that is off or not arriving, the lines to copy that recover it
              (nothing is run for you).
              Usage: unravis-blackbox doctor [--config <file>] [--json]
              Options: --config <file> --json
              Example: unravis-blackbox doctor --json`,
	"update-status": `  update-status  Read-only: say whether the installed program kept a previous copy
              (.old), whether an update is waiting to be confirmed, whether
              Unravis updates this recorder, and the self-update mode in the
              settings. Does not use the network and changes nothing.
              Example: unravis-blackbox update-status --json`,
	"bundle": `  bundle      One zip for one question: the recordings of the last --since (default
              2h, up to 7d), the settings, the newest server facts and a list of
              every file with its SHA-256, in <folder>\snapshots\. A second copy
              of the list, with the zip's own SHA-256, is written beside it.
              The end of the SQL Server, Redis and MongoDB logs is in it as
              times, fixed words and numbers only: a line of any other kind is
              counted, and no log text is copied. The recorder can also make a
              small one by itself (config set autoSnapshot...); status lists those.
              Options: --since 2h --out <name>`,
	"snapshot": `  snapshot    Copy the recordings into <folder>\snapshots\<name>-<date>-<time>.`,
	"run":      `  run         Record in this window instead of as a service (Ctrl+C to stop).`,
	"vm-probe": `  vm-probe    Read-only: list which VMware counters this host has and what they
              read. Options: --samples <1-10> --json`,
	"diag-probe": `  diag-probe  Test, read-only: ask one running .NET process for 20 s of runtime counters, then stop it. Needs --pid.`,
	"capture": `  capture     On demand, never by itself: capture network (bytes sent and received per
              program) or capture defender (Defender scan cost per program, file
              extension and scan type) for --seconds 5-300, from an administrator
              console. capture list and capture show <id> read saved results.
              Never records addresses, ports, file paths or command lines.`,
	"security-names": `  security-names
              Read-only, on this server only: show which security filter driver
              each placeholder (filter-1a2b3c4d) in the facts stands for. The
              names are never recorded or exported. Run as administrator.`,
	"version": `  version     Print the version.`,
}

// buildUsage assembles the full usage text from the table, in the order of helpGroups.
func buildUsage() string {
	var b strings.Builder
	b.WriteString("Unravis Blackbox %s\n\nUsage: unravis-blackbox <command> [options]\n\n")
	for _, g := range helpGroups {
		b.WriteString(g.heading + "\n")
		for _, v := range g.verbs {
			b.WriteString(verbHelp[v] + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(`Options for every command:
  --config <file>     blackbox.json (default: the installed copy, else next to this program)
  --key-file <file>   read key hash (default: the installed copy, else next to this program)
  --json              answer as one JSON line (for the Unravis installer)
`)
	return b.String()
}

// usageText is the full help. It carries one %s: the version.
var usageText = buildUsage()

// helpVerbs lists every verb that has a help paragraph, sorted.
func helpVerbs() []string {
	var vs []string
	for v := range verbHelp {
		vs = append(vs, v)
	}
	sort.Strings(vs)
	return vs
}

// printVerbHelp prints the paragraph of one verb and reports whether the verb is known.
func printVerbHelp(w io.Writer, verb string) bool {
	text, ok := verbHelp[verb]
	if !ok {
		return false
	}
	_, _ = fmt.Fprintln(w, text)
	return true
}

// runHelp answers `help [verb]`. A verb the program does not know exits non-zero
// with a one-line list of the verbs.
func runHelp(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintf(stderr, usageText, version)
		return exitOK
	}
	if printVerbHelp(stdout, args[0]) {
		return exitOK
	}
	_, _ = fmt.Fprintf(stderr, "no help for %q. The commands are: %s\n", args[0], strings.Join(helpVerbs(), ", "))
	return exitUsage
}

// wantsHelp reports whether the words after a verb ask for its help.
func wantsHelp(rest []string) bool {
	for _, a := range rest {
		if a == "--help" || a == "-h" || a == "-help" {
			return true
		}
	}
	return false
}
