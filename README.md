# Monster Jam

The Monster Jam guild's gear planner for World of Warcraft: Forever.

Sim your characters, settle on your best gear, and share it with the guild. In game, every item tooltip
shows who in the guild wants that item, and `/mjbis` shows everyone's lists.

## Getting started

1. Download **MonsterJam.exe** from the [latest release](../../releases/latest) and run it. Windows may warn
   about an unsigned app the first time: *More info > Run anyway*.
2. That's it for setup. The app finds your WoW Forever folder, installs the two addons it needs
   (Monster Jam BiS and WoWSims Exporter) and downloads the sim engine.
3. Log in to WoW on each character once, then log out or type `/reload`. Your characters appear in the app.

## Using it

- **Home**: your characters with their current gear, and your BiS lists.
- **Sim**: pick a character and the full WoWSims Forever sim opens with that character's gear and talents
  loaded. Swap gear on the Gear tab, or let the **Batch** tab find your best set and press **Equip**. Sim as
  often as you like. When you're happy, press **Save as my BiS**.
- Your list reaches the guild the next time that character logs in, or right away after `/reload`.
- **Guild**: everyone's wanted gear, with where each item drops. Search "who wants ..." by item or name.
- **Settings**: game folder, addon status, and starting with Windows to keep everything up to date.

The app updates itself, the addons and the sim engine.

### In game

- Item tooltips: **Monster Jam BiS:** with your own lists first, then guildmates in class colors.
- `/mjbis` opens the guild window. `/mjbis import <string>`, `/mjbis delete <spec>`, `/mjbis sync`,
  `/mjbis tooltip`, `/mjbis status`.

## How it fits together

| Part | Where | What it does |
| --- | --- | --- |
| **Monster Jam app** | `app/` (Go, standard library only) | The window, game data, sim engine, addon installs, updates. |
| **MonsterJamBiS addon** | `addon/MonsterJamBiS` | Stores lists, syncs them over the guild addon channel, tooltips, `/mjbis`. |
| **Sim engine** | [Omxz/forever](https://github.com/Omxz/forever/tree/monster-jam-bis), branch `monster-jam-bis` | WoWSims Forever plus a small bridge that lets the app load a character and read back the gear. |
| **WoWSims Exporter** | [wowsims/exporter](https://github.com/wowsims/exporter) | Saves each character's gear, talents and spec when they change; the app reads that. |

The app reads the game's SavedVariables files, which WoW writes when a character logs out or reloads. It
hands a saved list to the addon by rewriting `Interface\AddOns\MonsterJamBiS\Inbox.lua`, which the addon reads
at login. The window is Microsoft Edge in app mode, showing the app's own page; the sim runs inside it in a
frame, served by the engine on `127.0.0.1:47124`. The app itself listens on `127.0.0.1:47123`, and only the
page it opened (which carries a per-run token) can use it.

### Sync between guildmates

Addons can't reach the internet, but they can message each other on the guild addon channel. Each client
keeps every list it has seen, so lists reach members who were offline when they were posted:

- At login the addon sends a short manifest (which lists it has, and how new each is).
- Members who hold newer lists send them. For someone else's list, one online member relays it after a short
  random wait, and the rest stay quiet when they see it.
- Newest timestamp wins. Deleting a list spreads the same way.

The sync trusts the guild: a guildmate with a modified addon could overwrite someone's list. The owner fixes
it by saving again.

## Development

```
make test          # Lua 5.1 tests for the addon, Go tests for the app
make app           # dist/MonsterJam.exe (Windows, amd64)
make addon-zip     # dist/MonsterJamBiS-addon.zip
```

Pushing a tag like `v1.2.0` builds both and publishes a release, which the app picks up as an update.

The sim engine builds in the fork: every push to its `monster-jam-bis` branch runs the
*Monster Jam sim engine* workflow, which publishes `wowsimforever_windows_amd64.zip` as a release the app
downloads. To bring in upstream WoWSims changes, merge `wowsims/forever` master into that branch.

String formats are in [docs/FORMAT.md](docs/FORMAT.md). WoWSims and WoWSims Exporter are MIT-licensed; this
project links back to them as their authors ask.
