package dbhealth

import "api-audit-explorer/internal/bbsql"

// thisPCServer is the one shared "is this SQL Server name this PC" rule (bbsql.ThisPCServer). A variable so tests can fake it.
var thisPCServer = bbsql.ThisPCServer

// CertificateNeutral is the sentence of a certificate failure when nothing is known about the target (no tick is asked for, because it cannot be known
// whether the box is there or ticked). Installing the certificate is always true, so the sentence is never a dead end.
const CertificateNeutral = "The server's certificate is not trusted by this PC. Install it (or the authority that issued it) on this PC, then try again."

const certificateStart = "The server's certificate is not trusted by this PC."

// CertificateWords is the sentence of a certificate failure for what was really sent (HOTFIX-TRUST, BL-1208). It never asks for something that is
// already done or cannot be done:
//   - another computer: skipping the certificate check is for SQL Server on this PC only (BBC-06), so the way out is installing the certificate;
//   - this PC with the tick off: tick it;
//   - this PC with the tick on: the tick is not asked for again; Encrypt "Strict" always checks the certificate, so say that.
func CertificateWords(thisPC, trusted, strict bool) string {
	switch {
	case !thisPC:
		return certificateStart + ` "Trust server certificate" works only for SQL Server on this PC, so for this server install its certificate (or the authority that issued it) on this PC, then try again.`
	case !trusted:
		return certificateStart + ` Tick "Trust server certificate", then try again.`
	case strict:
		return `Encrypt "Strict" always checks the certificate, so "Trust server certificate" cannot skip it. Choose Mandatory under Encrypt, or install the server's certificate on this PC, then try again.`
	}
	return `The secure connection still failed with "Trust server certificate" on. Check that SQL Server is running on this PC under that name and port, then try again.`
}

// classifyConnectFor is ClassifyConnect with the target known: a certificate failure gets the words of what was sent for that server.
func classifyConnectFor(err error, t SQLTarget) *ConnectError {
	ce := ClassifyConnect(err)
	if ce.Code != "certificate" {
		return ce
	}
	return &ConnectError{ce.Code, CertificateWords(thisPCServer(t.Server), t.TrustServerCertificate, t.Encrypt == "strict")}
}
