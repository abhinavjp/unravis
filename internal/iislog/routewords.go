package iislog

import (
	"bytes"
	"strings"
)

// routeMaxWord is the longest word on the list.
const routeMaxWord = 16

const (
	extStatic  uint8 = 1
	extHandler uint8 = 2 // the name before it is part of the program: Login.aspx
)

var routeExtensions = map[string]uint8{
	"aspx": extHandler, "asmx": extHandler, "ashx": extHandler, "axd": extHandler, "svc": extHandler, "asp": extHandler, "cshtml": extHandler,
	"js": extStatic, "mjs": extStatic, "map": extStatic, "css": extStatic, "html": extStatic, "htm": extStatic, "json": extStatic, "xml": extStatic,
	"txt": extStatic, "png": extStatic, "jpg": extStatic, "jpeg": extStatic, "gif": extStatic, "svg": extStatic, "ico": extStatic, "webp": extStatic,
	"woff": extStatic, "woff2": extStatic, "ttf": extStatic, "eot": extStatic, "pdf": extStatic, "csv": extStatic, "xls": extStatic, "xlsx": extStatic,
	"doc": extStatic, "docx": extStatic, "zip": extStatic, "rdl": extStatic,
}

// routeWords is the only text a route can hold, apart from a template the administrator named (routenamed.go). There is one list and
// one rule: a segment is text only when all of it is made of these words. So a word may be added only when it is not a plausible given
// name, surname, nickname, company word, place or month, alone or joined to another listed word: TestBL800RouteWordsHoldNoNames checks
// the list, and every way to join its words, against testdata/names.txt and fails on any overlap. When in doubt, leave the word out:
// an administrator can name the route instead. Two listed words can still make a company's name (office and team, people and hr): no
// list can rule that out, which is why the first segment, where a client's own name stands, shows only routeRoots.
var routeWords = wordSet(routeWordList)

// routeRoots are the only first segments shown. Anything else there is {app}: the first segment is often the name of a client's
// virtual directory.
var routeRoots = wordSet(`api apis rest rpc soap graphql odata signalr hub hubs swagger health healthcheck auth oauth account login logout
signin signout scripts content static assets images css js fonts bundles dist lib app admin portal webhooks service services reports
docs public internal default index`)

// routeVersioned are the segments that a version such as v2 may follow. Anywhere else v12 can be a value.
var routeVersioned = wordSet(`api apis rest rpc soap graphql odata service services`)

// routeVerbs are the only words shown at a closed place: one directly after a collection noun, or one that has taken a value.
var routeVerbs = wordSet(`search export import list lookup filter query find create add update delete remove save bulk batch
upload download validate sync merge archive restore approve reject submit cancel print preview`)

// routeNouns name collections of people, organisations and their records. The place after a segment that holds one is closed from the
// start: /api/employees/<anything> is a member of the collection until it is one of routeVerbs.
var routeNouns = strings.Fields(`user profile contact people member group team organisation organization company companies tenant customer
client supplier vendor partner department division location office employee employer staff worker starter candidate applicant
payslip payrun invoice contract document file folder attachment record name email address token session role`)

func wordSet(list string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(list) {
		m[w] = true
	}
	return m
}

// hasNoun says a lower-case segment holds a collection noun. It looks for the letters, not for word borders, so it can only say yes
// too often.
func hasNoun(low []byte) bool {
	for _, n := range routeNouns {
		if bytes.Contains(low, []byte(n)) {
			return true
		}
	}
	return false
}

const routeWordList = `
api apis rest rpc soap graphql odata signalr hub hubs web www app apps application applications service services svc server client clients internal external
public private admin administration administrator system site sites portal portals gateway proxy proxies
auth authentication authenticate authorization authorize login logon logout logoff signin signout signup sso saml oauth oidc openid connect token tokens refresh
session sessions account accounts password passwords reset forgot change register registration verify verification validate validation confirm confirmation
mfa otp captcha identity identities role roles permission permissions policy policies security audit audits
user users profile profiles contact contacts people member members group groups team teams organisation organisations organization organizations
company companies tenant tenants customer customers supplier suppliers vendor vendors partner partners department departments division divisions location
locations office offices region regions country countries currency currencies language languages timezone timezones
employee employees employer employers employment staff worker workers starter starters onboarding offboarding recruitment
candidate candidates applicant applicants vacancy vacancies position positions hierarchy
payroll payrolls payrun payruns payslip payslips payment payments payelement payelements salary salaries earning earnings deduction deductions
allowance allowances bonus bonuses pension pensions tax taxes taxation benefit benefits expense expenses overtime total totals
calculate calculation calculations calculator recalculate accrual accruals entitlement entitlements balance balances rollback
absence absences sickness attendance timesheet timesheets shift shifts roster rosters schedule schedules
scheduler scheduling calendar calendars date dates period periods month months year years daily weekly monthly yearly annual
invoice invoices invoicing billing order orders product products item items category categories basket checkout quote quotes contract
contracts subscription subscriptions transaction transactions journal journals finance financial
report reports reporting dashboard dashboards widget widgets chart charts statistics stats metric metrics analytics analysis summary summaries
detail details overview history histories log logs logging event events activity activities notification notifications alert alerts message
messages messaging email emails sms reminder reminders inbox outbox template templates comment comments
document documents file files folder folders attachment attachments upload uploads uploader download downloads downloader import imports importer
export exports exporter print preview image images photo photos avatar media asset assets content contents static script scripts css js
img font fonts theme themes bundle bundles resource resources lib libs dist build
get set add create update edit delete remove save insert upsert put list lists search find filter filters query queries lookup lookups select
fetch load send submit approve approval approvals reject rejection cancel open start stop run runs execute process processes processing
processor complete completed pending active inactive enable enabled disable disabled archive archived restore copy clone move assign unassign
merge split sync synchronise synchronize synchronisation synchronization publish unpublish check checks exists available
availability generate generator batch bulk current latest recent previous next default
status health healthcheck heartbeat version versions information about help support error errors exception exceptions
test tests diagnostic diagnostics monitor monitoring setting settings config configuration configurations option options preference preferences
setup install wizard stage stages workflow workflows task tasks action actions trigger triggers queue queues
integration integrations webhook webhooks callback callbacks feed feeds rss index menu menus navigation header footer layout
view views form forms table tables column columns data database databases record records entity entities object
objects model models type types enum enums code codes value values name names number numbers reference references ref tag tags label
labels attribute attributes property properties parameter parameters metadata schema schemas definition definitions mapping mappings
address addresses postcode phone telephone iban survey surveys question questions answer answers feedback rating ratings review reviews
training course courses skill skills qualification qualifications appraisal appraisals objective objectives performance
passport passports sponsorship certificate certificates compliance declaration declarations submission submissions return returns hmrc rti
fps eps statutory maternity paternity parental unauthorised unauthorized forbidden handler controller cache caches
swagger docs documentation spec signature signatures esign consent consents gdpr terms privacy cookie cookies browser mobile device devices ios android
selfservice hr hrms crm cms autodiscover autocomplete typeahead suggest suggestion suggestions scriptresource webresource
request requests response responses result results warning warnings failure failures retry limit limits paging
multiple primary secondary custom customise customize full partial local remote
`
