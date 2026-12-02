# Connection check screen (one source, one button, one answer)

Date: 2026-12-02. Screen type: a list of saved data sources, each with a "check it works" action and an inline result.

Brief: a person who runs the Blackbox on one computer, with the recorder on a server, cannot tell whether SQL, Redis and Mongo are reachable and cannot find out why not. One button per source, a plain answer, one next step.

What similar tools do (from the vendors' public documentation as known; the links are the doc entry pages and were not re-fetched on the day):

- **Grafana data sources** have a "Save & test" button on the data source page. The result is one banner in place: a green "Data source is working" or a red message with the driver's text. The failure text is often the raw driver error. [Grafana data source settings](https://grafana.com/docs/grafana/latest/datasources/)
- **Azure Data Studio and SQL Server Management Studio** show the connection error in a dialog with a number and the driver text, and the fix is left to the reader. This is the gap this screen closes with a plain sentence and one next step.
- **Redis Insight** tests the connection in the "Add database" form, and a failure keeps the form open so the address or password can be fixed in place. [Redis Insight](https://redis.io/docs/latest/operate/redisinsight/)
- **MongoDB Compass** shows the failure under the connection string with the driver's message, and keeps the connection form open. [MongoDB Compass connect](https://www.mongodb.com/docs/compass/connect/)

Principles used (low cognitive load, ADHD friendly):

- One action per source, on the row where the person is looking. No separate "diagnostics" page.
- The answer appears in the same row, with a word and a shape (tick, cross, warning, dash), never colour alone.
- One sentence says what happened, one button says what to do. The technical code and "what was tried" sit behind a "?".
- No timers or spinners longer than the 8 second limit; a running check says so in words.
- Nothing is typed on this screen. A check never changes anything, and the screen says so once.

Visual style: the Unravis app shell as it is (same tokens, fonts, outlined buttons, chips), the Blackbox side panel layout, one row per source, the result opens inside its row.
