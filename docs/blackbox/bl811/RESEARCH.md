# BL-811 research notes

- Server text: `sqlrunner.go` built the ConnConfig with the fixed server `(local)`. go-mssqldb v1.12.0 takes a port in the connection
  text (`server,port`) and an instance as `server\instance`; with an instance and no port the driver asks the SQL Browser on UDP 1434.
- Trust: the pin is `probe.serverCertificate` (a PEM or DER file the service loads at start). The default fails closed for a self-signed
  instance certificate; that stays.
- The SQL service reads `blackbox.json` only at start. `Manager.ApplyConfig` restarts only the host service. After auto-off the SQL
  process keeps running idle and `EnableSQL` on a running service only clears the latch. A reach change therefore needs stop, then
  `EnableSQL`.
- TDS (MS-TDS): PRELOGIN is packet type 0x12 with an option table (VERSION, ENCRYPTION, INSTOPT, MARS, ending 0xFF). When the server
  answers with an encryption option other than NOT_SUP, the TLS handshake travels inside TDS packets (type 0x12, length-prefixed, at most
  4096 bytes each). After the handshake the server certificate is available from the TLS connection state; the client needs send nothing
  more. The real SQL Server TLS exchange is not verified here (the test listener wraps Go's TLS in the same framing).
- SQL Browser (MC-SQLR): request `0x04` plus the instance name over UDP 1434; the response starts `0x05` and holds `;`-separated
  `key;value` pairs including `tcp;<port>`.
- Reasons: go-mssqldb surfaces refused/unreachable as net errors, handshake and certificate problems as `tls` or `x509` errors, and a
  denied Windows login as an SQL error 18456 / "Login failed". The classifier checks a timeout first (a deadline error), then TLS, then
  login, then connect, then query, else other.
