# Blackbox first-run guidance

The tour helps a new investigator read the recorder’s status and notes using the five embedded example days.

- **Datadog** gives users in-context help through the `?` icon and step-by-step setup on the APM Service Setup page. Its public guide did not confirm when a product tour starts or whether it remembers dismissal. [Datadog getting started](https://docs.datadoghq.com/administrators_guide/getting_started/)
- **Grafana Cloud** offers a learning path that can run inside a Grafana stack. The published walkthrough shows Previous, Next and a step count. I could not verify when the in-product version appears automatically. [Grafana Cloud onboarding](https://grafana.com/docs/learning-paths/grafana-cloud-onboarding/)
- **Chrome DevTools** introduced an automatic What's New drawer on the first open of a new version. The current documentation describes short highlights, a manual reopening command and a preference to turn off automatic opening. [Release notes](https://developer.chrome.com/blog/devtools-release-notes), [What's New panel](https://developer.chrome.com/docs/devtools/whats-new)
- **Sentry** guides users through setup for their platform and verifies it by sending a first event. I could not verify the current signed-in product tour or its replay behavior. [Sentry Next.js setup](https://docs.sentry.io/platforms/javascript/guides/nextjs/)

The prototype uses one idea per step, a visible Skip tour button, a bordered Start the tutorial button, and a counter for the current run. Starting in What happened opens three steps in that view. Starting from the app header, Blackbox panel, or recording status opens the full path. Done and Skip tour mark the tour seen for the recording. Esc closes it for later.

Visual style: Use the existing Blackbox colors, spacing and type, with one highlighted target, a small Hint-style popover and details behind Show or ?.
