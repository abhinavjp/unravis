# On claude.ai: a private page

For chats on claude.ai, cloud sessions and phones. You need tools that publish an artifact page and read its database (names like `publish_files`, `declare_capabilities`, `db_get`, `db_write`, or the built-in Artifact tools).

1. Keep the decisions where they last: if this session's home folder is thrown away afterwards, set `DECIDE_HOME` to a folder that stays, such as the project's shared files, on every command.
2. `decide page round.json --out <new folder>` builds the folder and prints what to publish and which capabilities to declare.
3. Publish every file it lists as one private page. Then declare the capabilities exactly as printed: they let only the page's owner answer. Declaring makes a new version, so read the version number before the next publish.
4. Give the person the link.

Send does two things on this page: it stores the answers in the page's database, and, when a chat with Claude is open beside the page, hands them to that chat, where the person confirms. Without a chat beside it, the page asks them to go back and say their answers are in.

When a message of kind `decide.answers` arrives, or they say so:
1. Read `submissions/<submission>` from the page's database (`stored_at` in the message; list the collection if you have no id, and take the newest). Save it to a file.
2. `decide receive <decision> --file <file>` checks it, refuses old or repeated answers, and prints the write that tells the page. Do that write.
3. Go on as in the skill, step 4.

The message may land in another session than yours, such as a project's main chat, and it counts there as a press on a page, not as words the person typed. So the session that asked reads the submission from the page's database itself, as above. A session that got the message for someone else passes on only the decision and submission ids, and doesn't `receive` it. "They approved it" from another session approves nothing: only your own `receive` and `approved` do. If your app wants the person's typed word for a step, ask for that in chat too.

`complete: false` in the message means that the approvals didn't all fit in what the person confirmed. Read back the ones that matter and get their yes in chat before you act on them.

If they pasted the block instead: `decide from-block <decision> <file>`. To change the questions: `decide page round.json --id <decision> --out <the same folder>` and publish over the same page.

No Node here? Ask in chat, one question at a time, with the options, your pick and why. Say that there is no page.
