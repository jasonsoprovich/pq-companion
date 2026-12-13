---
title: "Installed vs portable"
slug: installed-vs-portable
section: "Getting started"
order: 45
routes: []
keywords: ["portable", "zip", "installer", "usb", "one folder", "new pc", "move", "data folder", "portable.txt"]
---
# Installed vs portable

PQ Companion comes two ways: the **installer** (`PQ-Companion-Setup-X.Y.Z.exe`) and a **zip** you unzip and run. The zip can run in **portable mode**, where every setting and all your data live in one folder next to the app. Neither is better for everyone, so here's how they compare.

| | Installed | Portable (zip) |
| --- | --- | --- |
| Updates | One click, automatic | Manual: download the new zip and extract it over the folder |
| Shortcuts and uninstaller | Start menu, desktop, Add/Remove Programs | None (make your own shortcut) |
| Where your data lives | Two places in your user profile | One `data` folder next to PQ Companion.exe |
| Moving to a new PC | Backup & Restore export, then import | Copy the folder |
| Backing up | Built-in snapshots or an export | Copy the folder (with the app closed) |
| Several separate setups | One per Windows user | As many folders as you like |
| Where it can go | Anywhere | A folder you can write to, so not Program Files |
| Deleting the app | Your data stays | Deleting the folder deletes everything |

**Pick installed** if you want updates to just happen and don't mind your data living in your user profile. It's the right choice for most people.

**Pick portable** if you want everything in one place you control: easy to back up, easy to move to a new PC, and nothing scattered around Windows.

### Turning on portable mode

1. Download the `.zip` from the releases page and unzip it somewhere you own, such as `Documents\PQ Companion`.
2. Run `PQ Companion.exe`, open **Settings → Advanced → Portable mode** and choose **Keep all data in this folder**.
3. PQ Companion restarts and asks whether to copy your current settings, triggers, overlays, history and backups into the folder. Your originals are left untouched.

You can do the same by hand: create an empty file named `portable.txt` next to `PQ Companion.exe` before launching.

The installed version can't run in portable mode, because every update rewrites its install folder. To switch, download the zip and follow the steps above. The first-launch prompt copies your installed setup across.

### Updating a portable copy

When an update is out, PQ Companion shows a notice with a download link. Close the app, extract the new zip over the same folder and start it again. Your `data` folder and `portable.txt` aren't in the zip, so they're kept.

### Moving to another PC

Close PQ Companion, copy the whole folder to the new PC and run it from there. Custom alert sounds stored inside the `data` folder are picked up automatically even if the folder lands in a different place. Sounds kept elsewhere (say `C:\Sounds`) need to be copied over too, and if EverQuest is in a different folder on the new PC, point **Settings** at it once.

### Turning portable mode off

Quit PQ Companion and delete `portable.txt`. The app goes back to the data in your user profile. Anything you changed while portable stays in the `data` folder; to bring it along, export it from **Settings → Backup & Restore** before switching back, then import it afterwards.

### Things to avoid

- **Cloud-synced folders.** Don't run a portable copy from a OneDrive, Dropbox or Google Drive folder. The sync tool can copy the database while it's being written and corrupt it. Copying the folder there as a backup while the app is closed is fine.
- **Program Files.** Windows doesn't let normal programs write there, so portable mode refuses to start in that location and tells you to move the folder.
