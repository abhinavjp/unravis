# Upgrade and uninstall

The same `unravis-setup.exe` upgrades, repairs and removes Unravis. Run a newer setup over an installed Unravis and it upgrades it. Run the same version again and it repairs it. To remove Unravis, use **Installed apps** in Windows Settings, or run `unravis-setup.exe --uninstall`. For a first install, see [Install](install.md).

> NOT RUN: needs a clean VM. Upgrade, repair and uninstall were tested with fakes for the registry, services, firewall and the Windows approval prompt. They have not yet run against a real install.

## Checking for a newer version

To see which version you have, and whether a newer one exists, open the Updates panel. Click the version label in the top bar (for example **rc.79**). On a narrow window, click **More**, then **Updates**. The panel opens on the right.

Press **Check for updates** to ask the update server at any time. Unravis also asks by itself, every 30 minutes by default. To change how often, or to switch it off, use **Automatic updates** in the same panel.

The check reads a small signed file from github.com (`abhinavjp/unravis`, release `update-feed`). Unravis ignores the answer unless the signature is valid.

You can see three answers:

- **Unravis is up to date.** Nothing to do. It may add that a newer version is on hold, and say why.
- **An update is available.** A button lets you update. The steps after **Update now** are in [Update step by step](#update-step-by-step) below.
- **Could not check.** This shows when you are offline. Check your connection and try again later.

If you install by hand with the installer, check it against `SHA256SUMS.txt` from the same release before you run it. It upgrades in place.

## Update step by step

The pictures below were taken from a real update from rc.79 to rc.81 on Windows, using the clicks described here.

1. **Open the Updates panel.** Click the version label in the top bar, for example **rc.79**.

   ![The top bar of Unravis with the version label rc.79, light](update-guide-images/update-1-version-label-light.png)

   On a narrow window the label is inside **More**. Click **More**, then **Updates**.

   ![The More menu on a narrow window, with Updates in the list, light](update-guide-images/update-8-narrow-more-menu-light.png)

2. **Look at the panel.** **This version** shows the version you have, the channel and when Unravis last asked. Under **Automatic updates** are two switches. **Check for updates by itself** lets Unravis ask on its own. **Install updates by itself** lets Unravis also install an update when nobody is using the app, and reopen. Leave **Install updates by itself** off if you want to choose the moment.

   ![The Updates panel on a wide window, light](update-guide-images/update-2-updates-panel-light.png)

   ![The Updates panel on a narrow window, up to date, light](update-guide-images/update-9-narrow-updates-light.png)

3. **Press Check for updates.** If a newer version exists, the panel says **Version rc.81 is ready to install**, and a bar at the top of the page says the same. Both have an **Update now** button.

   ![The Updates panel with Version rc.81 is ready to install, light](update-guide-images/update-3-update-available-light.png)

4. **Press Update now.** A window asks **Update to rc.81?** It shows the move from rc.79 to rc.81 and says that Unravis closes and reopens by itself in about a minute, that your cases and settings stay as they are, and that Unravis goes back to the old version on its own if the new one does not start. **Read the release notes** opens the notes first. **Later** closes the window and changes nothing. Press **Update now** in this window to go on.

   ![The confirmation window Update to rc.81, light](update-guide-images/update-4-confirm-light.png)

5. **Wait.** A window shows four steps: downloading the update, checking its signature, installing, and reopening Unravis. Keep Unravis open. **Hide** closes the window while the update goes on, and **Show details** in the panel brings it back. If an update does not install, Unravis goes back to the version you had, nothing is lost, and the panel offers **Try again**.

   ![The window Installing rc.81 with its four steps, light](update-guide-images/update-5-installing-light.png)

6. **Unravis reopens.** The version label now shows the new version, and a line at the top says **Updated to 0.1.0-rc.81.** Press **OK** to close it.

   ![Unravis after the update, with the version label rc.81 and the line Updated to 0.1.0-rc.81, light](update-guide-images/update-6-updated-light.png)

7. **Read what changed.** In the Updates panel press **See what's new** under **Release notes**. The window shows short headlines and highlights, with **Scroll for more** when a slide has more text. Use **See earlier versions** or **See the full list** to move from the tour to the list, then **Open Update history** for older releases. **Got it** closes the window.

   ![The What's new window for rc.81, light](update-guide-images/update-7-whats-new-light.png)

Installing an update keeps your cases and saved connections.

## Upgrade

The heading names both versions, for example **Upgrade Unravis 0.9.2 to 1.0.0**. The checks are the same as for an install. There is no Options step: the upgrade keeps the choices of the first install (scope, folder, Blackbox, firewall rule), which setup saved in `setup-state.json` in the program folder. If Unravis is open, setup asks it to quit and closes it if it is still running (see [Upgrade while Unravis is open](#upgrade-while-unravis-is-open)). When the upgrade is done, press **Open Unravis** on the Done screen to start the new version.

![Upgrade Unravis 0.9.2 to 1.0.0, dark](screenshots/P11/p11-upgrade-dark.png)
![Upgrade Unravis 0.9.2 to 1.0.0, light](screenshots/P11/p11-upgrade-light.png)

What an upgrade does:

- Stops the key keeper and Blackbox services, if they are installed, and starts them again with the new programs.
- Copies the new program files. The old ones go into a backup folder, `.setup-backup-<time>` in the program folder, until the new Unravis has started once. Then the backup is removed. If any step fails, the old files come back from it.
- Replaces the Blackbox program and keeps its settings, with a copy in `blackbox.json.bak` next to them.
- Rewrites the Start menu and Quit Unravis shortcuts, and the Desktop shortcut unless it points to another program.
- Keeps the sign-in setting you chose from the tray. Setup reads it from the Startup shortcut, not from a checkbox. If the setting is on and the shortcut is an older one without `--background`, the shortcut is rewritten.

What an upgrade never touches:

- Your cases and saved connections, in your own folder or in the shared folder `C:\ProgramData\Unravis`.
- The sealed files: saved passwords and the Blackbox read key. They are sealed with Windows data protection for one account. Setup never changes which account the keeper service runs as, because a different account could never open them again.
- The Blackbox recordings.

**Going back to an older version** is refused unless you run setup with `--allow-downgrade`. There is no button for it. An older Unravis may not read cases saved by a newer one.

## Upgrade while Unravis is open

Setup first asks the running Unravis to quit, as **Quit Unravis** in the tray does. It waits up to 5 seconds. Anything from the program folder still running after that is ended. Setup asks you first: the **Close Unravis for me** box appears only while Unravis is open, is ticked by default, and must stay ticked. With it unticked, the upgrade stops before it changes anything.

A graceful quit reaches your copy only when the setup window and its administrator part run as the same Windows account. If an administrator from another account approves the Windows prompt, setup ends the program instead. Before it ends a process, setup checks the program path, so it never ends a process that is not the installed program.

If Unravis is open for another person on this PC, setup closes nothing and the check fails.

## Repair

Repair puts back the program files, shortcuts, Installed apps entry, services and folder permissions, as the first install made them. It touches no data. Use it when Unravis does not start or a shortcut is gone. Run the same version of setup again, or run `unravis-setup.exe --repair`. Repair rewrites the Desktop, Start menu and Quit Unravis shortcuts. It rewrites the sign-in shortcut only when that shortcut is already there: repair takes the sign-in setting from it, so a removed sign-in shortcut stays off.

![Repair Unravis 1.0.0, dark](screenshots/P11/p11-repair-dark.png)
![Repair Unravis 1.0.0, light](screenshots/P11/p11-repair-light.png)

## Uninstall

Always removed: the program files, the shortcuts and the Installed apps entry. The shortcuts are the Desktop Unravis shortcut, the Start menu entries Unravis and Quit Unravis, and the sign-in shortcut in your Startup folder. Each one is removed only when it points to this installation. For an install for everyone on this PC, the key keeper service too. With a Blackbox, the Blackbox service and its firewall rule too.

Your data stays unless you tick it:

- **Also delete my cases and saved connections** (just for me), or **Also delete the cases and saved connections of everyone on this PC** (for everyone). Ticking it asks you to type `DELETE` to confirm. **Remove and delete data** stays off until you do (the button is red and has that name while a box is ticked; with nothing ticked it says **Remove**). The screen shows the folder and its size.
- **Also delete the Blackbox recordings.** Ticking it asks you to type the Blackbox's name exactly.

The approval screen repeats what you ticked before Windows asks. Deleted data is deleted for good, not moved to the Recycle Bin. This cannot be undone. Copy anything you want to keep first.

![Remove Unravis, with the shared data ticked, dark](screenshots/P11/p11-uninstall-dark.png)
![Remove Unravis, with the shared data ticked, light](screenshots/P11/p11-uninstall-light.png)

What is never removed:

- The shared data of everyone on this PC, unless you tick it and type `DELETE`. Without that, the shared folder and its record in the registry stay, so a later install finds every case as it was.
- Cases from before the install for everyone, in your own folder `%LOCALAPPDATA%\APIAuditExplorer`. An uninstall for everyone never removes them.
- Files you added to the program folder yourself.

The Done screen lists what was kept and where. If something could not be removed, it is listed under **Left behind** with its path, and setup exits with code 5.

## Shortcuts and start at sign-in

Install, upgrade and repair write the shortcuts for the Windows account that runs setup. Uninstall removes them. A shortcut is replaced or removed only when it points to this installation's program. A link that points to another program is kept and listed under **Left behind**.

- The tray item **Start at sign-in** changes the Startup shortcut only when that shortcut is Unravis's own. A `Unravis.lnk` in your Startup folder that points to another program is not changed by the tray item; delete it yourself if you want to use the tray item.
- The sign-in shortcuts that other Windows accounts created from the tray stay behind after uninstall and point to a program that is gone; they do nothing harmful, and each account can delete `Unravis.lnk` from its own Startup folder.
- A failed install leaves none of the new shortcuts behind. They are written as part of the run, and a failed run puts them back with everything else.

## Silent upgrade, repair and uninstall

```
unravis-setup.exe --silent --upgrade --config setup.json
unravis-setup.exe --silent --repair
unravis-setup.exe --silent --uninstall [--config setup.json]
```

An upgrade or repair always keeps the choices of the first install, whatever the config file says, so its config file can be just `{}`. A silent upgrade or repair never closes a running Unravis: close it first.

A silent uninstall without a config file keeps all data. To delete data, the config file must say so with an explicit `true`:

```json
{ "uninstall": { "deleteCases": true, "deleteRecordings": false } }
```

A key that is left out or set to `null` counts as `false` and keeps that data, and `"uninstall": null` is the same as no `uninstall` object. Write `true` and `false` without quotes: anything else, for example `"true"` in quotes, stops setup with a sentence that names the key. An `uninstall` object in a config file for an install is refused. The exit codes and the log are the same as for an install (see [Install](install.md)).

## Command line and AI tools

`unravis update status` and `unravis update check` say whether a newer version exists, as the AI tool `update_status` does (only for an AI tool you run yourself on this PC). None of them downloads or installs anything. Upgrade and uninstall are done with the installer or the app.
