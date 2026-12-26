package iislog

import "strings"

// routeMaxWord is the longest word on the list.
const routeMaxWord = 16

const (
	wordAlone  uint8 = 1 // may be a whole segment
	wordInside uint8 = 2 // also a person's name or surname (Page, Bill, May): only next to a wordAlone word, as in PageList
)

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

// routeWords is the only text a route can hold. Before adding a word, make sure it is not also a person's name, a company or a place
// (TestRouteWordsHoldNoNames); if it is, put it in the second list or leave it out.
var routeWords = func() map[string]uint8 {
	m := map[string]uint8{}
	for _, w := range strings.Fields(routeWordsAlone) {
		m[w] = wordAlone
	}
	for _, w := range strings.Fields(routeWordsInside) {
		m[w] = wordInside
	}
	return m
}()

const routeWordsAlone = `
api apis rest rpc soap graphql odata signalr hub hubs web www app apps application applications service services svc server client clients internal external
public private common shared core admin administration administrator management manager managers manage system systems site sites portal portals gateway proxy
auth authentication authenticate authorization authorize login logon logout logoff signin signout signup sso saml oauth oidc openid connect token tokens refresh
session sessions account accounts password passwords reset forgot change register registration verify verification validate validation confirm confirmation
mfa otp captcha identity identities role roles permission permissions policy policies claim claims scope scopes security audit audits
user users profile profiles contact contacts person persons people member members group groups team teams organisation organisations organization organizations
company companies tenant tenants customer customers supplier suppliers vendor vendors partner partners department departments division divisions location
locations office offices region regions country countries currency currencies language languages timezone timezones culture cultures
employee employees employer employers employment staff worker workers starter starters leaver leavers joiner joiners onboarding offboarding recruitment
candidate candidates applicant applicants vacancy vacancies job jobs position positions grade grades title titles hierarchy
payroll payrolls pay payrun payruns payslip payslips payment payments payelement payelements salary salaries wage wages earning earnings deduction deductions
allowance allowances bonus bonuses pension pensions tax taxes taxation benefit benefits expense expenses overtime rate rates net total totals
calculate calculation calculations calculator recalculate accrual accruals entitlement entitlements balance balances rollback
absence absences leave leaves holidays sickness sick attendance timesheet timesheets shift shifts rota rotas roster rosters schedule schedules
schedulers scheduler scheduling calendar calendars date dates time times period periods week weeks month months year years daily weekly monthly yearly annual
invoice invoices invoicing billing order orders product products item items category categories stock basket cart checkout quote quotes contract
contracts subscription subscriptions transaction transactions ledger journal journals budget budgets cost costs finance financial
report reports reporting dashboard dashboards widget widgets chart charts graph statistics stats metric metrics analytics analysis summary summaries
detail details overview history histories log logs logging trace event events activity activities notification notifications alert alerts message
messages messaging email emails mail sms push reminder reminders inbox outbox template templates letter letters comment comments note notes
document documents file files folder folders attachment attachments upload uploads uploader download downloads downloader import imports importer
export exports exporter print preview image images photo photos avatar media asset assets content contents static script scripts style styles css js
img font fonts theme themes bundle bundles resource resources lib libs dist build
get set add create update edit delete remove save insert upsert patch put list lists search find filter filters query queries lookup lookups select
fetch load send submit approve approval approvals reject rejection cancel close open start stop run runs execute process processes processing
processor complete completed pending active inactive enable enabled disable disabled archive archived restore copy clone move assign unassign link unlink
merge split sync synchronise synchronize synchronisation synchronization publish unpublish lock unlock check checks count counts exists available
availability generate generator batch bulk all for from with and of in the me current latest recent previous next new old default
status state states health healthcheck ready live heartbeat version versions info information about help support error errors exception exceptions
test tests diagnostic diagnostics monitor monitoring setting settings config configuration configurations option options preference preferences
setup install wizard step steps stage stages workflow workflows task tasks action actions rule rules trigger triggers queue queues
integration integrations webhook webhooks callback callbacks feed feeds rss sitemap index home menu menus navigation nav header footer layout
view views form forms fields table tables grid row rows column columns data dataset datasets database databases record records entity entities object
objects model models type types enum enums code codes keys value values id ids name names number numbers reference references ref tag tags label
labels attribute attributes property properties parameter parameters metadata schema schemas definition definitions mapping mappings map maps
address addresses postcode phone telephone iban survey surveys question questions answer answers feedback rating ratings review reviews
training course courses skill skills qualification qualifications appraisal appraisals objective objectives performance goal goals
visa visas passport passports sponsorship certificate certificates compliance declaration declarations submission submissions return returns hmrc paye rti
fps eps nino statutory maternity paternity adoption parental unauthorised unauthorized forbidden handler controller proxies cache caches
swagger docs documentation spec signature signatures sign esign consent consents gdpr terms privacy cookie cookies browser mobile device devices ios android
selfservice hr hrms crm erp cms autodiscover autocomplete typeahead suggest suggestion suggestions scriptresource webresource
request requests response responses result results warning warnings success failure failures retry limit limits pages paged paging
single multiple primary secondary custom customise customize standard general global local remote direct advanced basic simple full partial
home sales marketing
`

const routeWordsInside = `
any april august bank banks best bill bills book books branch branches by case cases day days english field french grant grants gross hall
has holiday house is june key law long main major march mark may my on or page ping post price prices read reader self short spring summer
to winter writer
`
