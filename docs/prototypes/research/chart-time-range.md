# Chart time range (custom From/To) - research, 2026-12-22
Visual style: the existing Open charts toolbar; one segmented control, custom fields appear only when asked.
Seen:
- Amplitude, LogRhythm: quick picks and Custom kept apart; custom has start and end date+time; future times refused. https://docs.logrhythm.com/axon/docs/date-and-time-picker
- PowerFleet, ServiceNow: range limited by retention (blocked, or silently no extra data). Neither suits us: we warn and proceed. https://www.servicenow.com/docs/r/Tm19yM2Ui3~uN9XFBacppg/cCGdGWRBdIXF7sgW35zw1w
- Looker community: users want a warning when the start is before the data begins. https://www.googlecloudcommunity.com/gc/Modeling/Looker-Dashboard-Filter-Warning-for-Historical-Data-Selection/td-p/899467
Take (low cognitive load): one question per line; say the earliest held date; never block; empty stretches say why in words; one action in each warning; times labelled with the zone.
Not checked: Grafana and Datadog docs (search returned none).
