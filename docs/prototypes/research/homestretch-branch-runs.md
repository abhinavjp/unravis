# Homestretch: branch to runs, research note

## 1. Goal and real data
Branches develop and master each have a recent run history (pass/fail, event type push or pull request, time, duration, check name); a person wants to see one branch's runs and open one run. The user is one investigator, not a CI expert. Today branches, pull requests and runs share one Overview, and a separate flat Runs list filters by text and event type.

## 2. What similar screens do
- Buildkite: branch filter atop the builds list, chosen branch shown in the breadcrumb. [changelog](https://buildkite.com/resources/changelog/250-improved-filtering-for-builds/)
- CircleCI: Pipelines page dropdown, one branch or all. [changelog](https://circleci.com/changelog/branch-and-my-pipelines-filters-now-available-in-new-ui)
- Vercel: Deployments tab with Branch and Status filters kept in the URL. [changelog](https://vercel.com/changelog/deployment-filters-for-project-dashboard)
- GitLab: pipelines listable per branch; only the API is confirmed. [docs](https://docs.gitlab.com/api/pipelines)
- GitHub Actions: `branch:main` run filter; from memory, unconfirmed. [docs](https://docs.github.com/en/actions/how-tos/manage-workflow-runs)
- TeamCity: per-configuration branch filter limits visible branches. [docs](https://www.jetbrains.com/help/teamcity/branch-filter.html)
- Azure DevOps, Argo CD, Octopus: nothing confirmed; not used.

## 3. Patterns to copy, and why they fit our user
- Branch as entry point: click develop or master, land on its runs. One question per screen.
- Branch name in the heading or breadcrumb (Buildkite), so the user always knows where they are.
- Branch in the URL (Vercel), so Back works.
- Short rows or chunked cards: status icon plus word, event type, time ago, duration; click opens the run. [Progressive disclosure](https://design.intuit.com/adhd-and-design/) keeps detail inside the run.
- Numbers first ("3 of last 10 failed").
- An All branches option (CircleCI), so nothing is hidden.

## 4. Patterns to avoid, and why
- Free-text or wildcard filters (Buildkite, GitHub): they need syntax knowledge.
- A dropdown as the only way in (CircleCI, Vercel): it hides choices and forces recall.
- Many filters at once: more decisions before any result.
- Colour as the only pass/fail signal: fails [WCAG 1.4.1](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html).
- A flat Runs list left as a rival route to the same data.

## 5. Visual style
One focal point per screen; status as icon plus word plus colour; numbers first; roomy rows; details collapsed until a run is opened.
