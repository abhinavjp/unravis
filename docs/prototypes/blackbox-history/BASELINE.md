# Baseline

Baseline commit: fa50583165aade9b3b74764465c808cdd044373d

## Baseline verified
Render set: blackbox-status-charts prototype (the card this screen opens from) viewed as a screenshot; fix labels read from the web sources below.
Backend: yes

## Backend trace
- internal/bbhistory/contract.go:1 the history.v1 request, response and status words
- web/src/lib/blackboxCatalogue.ts:1 plain names of the recorder parts
- web/src/brand/tokens.css:1 colours, light and dark

## Delta
| Change | Where | Reason |
|---|---|---|
| Look back button | Blackbox card | Only way in; charts cannot ask for a custom past range |
| Look back screen | new | BL-1211 packet H9: several servers, custom range, coverage with reasons |
