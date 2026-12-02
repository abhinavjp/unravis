# Connect an AI tool

Unravis can let an AI tool, such as Claude or Codex, look at your audit data for you. The AI only reads. It cannot change a source, a case or a database, and it never sees a password or a key. This page shows the three ways to connect one, how to switch each on, and what to do when it does not work.

## Which way should I use?

| Way | What it is | Use it when |
|---|---|---|
| MCP | A small helper the AI tool starts by itself. It gives the tool 13 read-only tools, such as "list my sources" and "compare two periods". | You chat with an AI tool and want it to investigate a slowdown. This is the usual choice. |
| Command line | The `unravis` command in a terminal. Every command can print JSON with `-o json`. | You, a script, or an AI tool that can run commands want an answer you can save or check. |
| Code mode | You (or an AI) write one short script. It asks many questions in one go and returns one answer. | A job needs many reads put together, for example every slow API of one day. It is off until you switch it on. |

All three use the same tools, so they give the same answers. Everything below is read-only. The only commands that change anything are `unravis app start`, `unravis app stop` and `unravis code run`.

## What every way needs

- Unravis is running for your Windows user. It can run with no window: `unravis app start --headless`.
- At least one source is connected in the app (see [Sources](sources.md)).
- You never paste a token, a key or a password into a chat or a config. None is needed. The helper and the command line find the running app by themselves.

## Find the program

Setup puts two programs on your PC. Pick the right one.

| Program | Where it is | What it is for |
|---|---|---|
| `unravis.exe` in the install folder | `%LOCALAPPDATA%\Programs\Unravis` (Just for me) or `C:\Program Files\Unravis` (For everyone on this PC) | The app. The AI tool starts it with `--mcp` as its helper. Use this one in MCP settings. |
| `unravis.exe` in the `bin` folder of the install | `<install folder>\bin` | The command line. Setup adds this folder to your PATH. Open a new terminal after setup. |

In the blocks below, `<INSTALL FOLDER>` means the folder you chose in setup. Replace it with the real path. Use forward slashes (`C:/Program Files/Unravis/unravis.exe`) in JSON and TOML files, so you do not have to double the backslashes.

## 1. MCP

There is nothing to switch on in Unravis. Keep it running, then tell your AI tool where the helper is. The helper is `unravis.exe --mcp`. It talks to the tool over standard input and output.

A long comparison can take up to five minutes, so give the tool a timeout of at least 310 seconds.

**Claude Code**

```
claude mcp add --transport stdio --scope user unravis -- "<INSTALL FOLDER>\unravis.exe" --mcp
```

To also set the timeout, put this in a `.mcp.json` file instead:

```json
{
  "mcpServers": {
    "unravis": {
      "type": "stdio",
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"],
      "timeout": 310000
    }
  }
}
```

**Claude Desktop** (file `%APPDATA%\Claude\claude_desktop_config.json`; restart Claude Desktop after saving)

```json
{
  "mcpServers": {
    "unravis": {
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"]
    }
  }
}
```

**Cursor** (file `%USERPROFILE%\.cursor\mcp.json`, or `.cursor\mcp.json` inside one project)

```json
{
  "mcpServers": {
    "unravis": {
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"]
    }
  }
}
```

**Codex** (file `%USERPROFILE%\.codex\config.toml`, or `.codex\config.toml` in a trusted project)

```toml
[mcp_servers.unravis]
command = "<INSTALL FOLDER>/unravis.exe"
args = ["--mcp"]
startup_timeout_sec = 10
tool_timeout_sec = 310
```

User ids, user agents and IP addresses read `hidden-1`, `hidden-2` and so on. To let the AI see the real values, add `"--mcp-allow-identifiers"` to `args`. Do that only if you need it.

An AI tool that you did not start yourself on this PC gets only what you approve in **AI access** in the app. The Blackbox tools are only for a tool you run yourself on this PC.

## 2. The command line

Nothing to switch on. Open a terminal and run:

```
unravis doctor
unravis sources list
unravis capabilities
```

- `unravis doctor` checks the command line and its link to the running app.
- `unravis sources list` lists your sources (it needs the app).
- `unravis capabilities` prints what an AI tool can use, in plain text. Add `-o json` for the full list.
- `unravis help --json` prints every command with its options, for a tool to read.
- Add `-o json` to any command to get data. `unravis schema` describes each operation.

If the app is not running, `unravis app start --headless` starts it with no window.

## 3. Code mode

Code mode runs a short script in a safe runner that is closed off from the rest of your PC. It cannot reach the internet or your files. The script calls the same tools as `await unravis.<tool>(input)` and returns one value.

Turn it on:

1. In the app, open **Code mode** (click the badge at the top, or open its settings).
2. Step 2, "Switch on": choose **Switch code mode on**.
3. Step 5, "Command line": open a window for 1 to 60 minutes. The window is kept in memory only. It shuts by itself, when you switch code mode off, and every time Unravis starts.
4. Open a case in the app. A run is recorded in the open case.
5. In a terminal:

```
unravis code types
echo "const r = await unravis.audit_list_sources(); return r.error ?? r.sources;" | unravis code run -
```

`unravis code types` prints the names and shapes a script can use. A script is at most 256 KiB, makes at most 50 tool calls, and may run 1 to 120 seconds (`--timeout-ms`). Today, scripts run from the command line. Over MCP they run only for an AI host that holds its own approval in **AI access**.

## Try it

Ask your AI tool:

> Use the Unravis tools. Read the guide, then list my sources and tell me their names.

You should see the tool call `audit_get_guide`, then `audit_list_sources`, and an answer that names your sources. With the demo (`unravis.exe --demo`) the answer names two sources, Demo West and Demo East. The AI should not show you any key or token. If it does not see the tools, use the list below.

To check the same thing without an AI, run `unravis sources list` in a terminal. It prints the same sources.

## When something does not work

| What you see | What to do |
|---|---|
| "Unravis is not running" (from MCP or the command line) | Start Unravis, or run `unravis app start --headless`. Then try again. The helper looks for the app on every call, so no restart of the AI tool is needed. |
| The AI tool does not list the Unravis tools | The path is wrong or points to the wrong program. Use `unravis.exe` in the install folder (not the one in `bin`), with the argument `--mcp`. Check the quotes around a path with spaces. Save the config and restart the AI tool. |
| "Start the dashboard, then retry" | The app is closed. Start it. |
| A token is asked for | You should not need one. Take any `--port` and any token out of the config, and let the helper find the app. Never paste a token into a chat. |
| The port is busy | Leave out `--port` when you start Unravis, and Windows picks a free one. The helper finds it by itself. |
| The AI says there are no sources | Connect a source in the app first (see [Sources](sources.md)), then ask for the list again. |
| "No case is open to record this run in" (`no_case`) | Open a case in the app, or name an open case with `--case ID`. Only code mode needs a case. |
| "Code mode is switched off, so nothing was run" (`code_mode_off`) | Code mode is off. Turn it on in the app's Code mode settings. |
| "The command line is not allowed to run scripts right now" (`cli_closed`) | The command line window ran out. In the app, open Code mode and allow the command line for a while. |
| A comparison takes a very long time | It can take up to five minutes. Give the AI tool a timeout of at least 310 seconds, and ask it to run one comparison at a time. |
| Anything else | Run `unravis doctor`, then see [Troubleshooting](troubleshooting.md). |

For what the AI can and cannot read, see [Security](security.md).

## A list the AI can read

An AI tool does not need this page. It can read one short list of every tool, command and code mode function, with arguments, examples and limits:

- Over MCP: call `audit_get_guide`. The answer ends with the list.
- In a terminal: `unravis capabilities` (text) or `unravis capabilities -o json` (full detail).
- The same text is in the file `docs/llms.txt` of the Unravis project.

The list is made from the real tools every time the app is built, so it always matches this version.
