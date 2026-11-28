# Monster Jam BiS

Sim-based best-in-slot lists for the Monster Jam guild in World of Warcraft: Forever.

Everyone sims their own character in WoWSims, picks their BiS from the results, and shares it with the
guild. In game, every item tooltip shows who in the guild has that item as BiS, and `/mjbis` shows
everyone's full lists.

There are three parts:

| Part | What it does |
| --- | --- |
| **WoWSims, Monster Jam build** (`monster-jam-bis` branch of our fork of [wowsims/forever](https://github.com/wowsims/forever)) | The normal sim plus an **Export > Monster Jam BiS** button that turns the gear you have equipped in the sim into a BiS string. |
| **Companion app** (`MonsterJamBiS-Companion.exe`) | Installs and updates the addon, and drops your BiS string into the addon so you don't have to paste it in game. |
| **MonsterJamBiS addon** | Stores the lists, syncs them with guildmates over the guild addon channel, adds tooltip lines and the `/mjbis` window. |

## For guild members

1. Download `MonsterJamBiS-Companion.exe` from the [latest release](../../releases/latest) and run it. A page
   opens in your browser. Windows may warn about an unsigned app the first time: *More info > Run anyway*.
2. Pick your WoW Forever folder (it finds the usual places) and press **Install / update addon**.
3. Open WoWSims, import your character with the WoWSims exporter addon, and use the **Batch** tab to
   find your best gear. Press **Equip** on the winning row.
4. **Export > Monster Jam BiS**, copy the string, paste it into the companion with your character's name,
   and press **Send to addon**.
5. Log in on that character (or `/reload`). The addon imports the list and shares it with the guild.

No companion? Install the addon from `MonsterJamBiS-addon.zip` (unzip into
`World of Warcraft\_forever_\Interface\AddOns`) and paste the string in game: `/mjbis` > **Import my BiS**.

Until the Monster Jam sim build is deployed, any WoWSims gear set can be turned into a string by hand:
see [docs/FORMAT.md](docs/FORMAT.md).

### In game

- Item tooltips: **Monster Jam BiS:** with your own lists first ("Your BiS - Affliction (Main Hand)"),
  then guildmates in class colors.
- `/mjbis` opens the window: everyone's lists on the left, the picked list on the right. Shift-click an
  item to link it in chat.
- `/mjbis import <string> [label]`, `/mjbis delete <spec>`, `/mjbis sync`, `/mjbis tooltip` (on/off),
  `/mjbis status`.

## How sync works

Addons can't reach the internet, but they can message each other on the guild addon channel. Each client
keeps every list it has seen (saved per account), so lists reach members who were offline when they were
posted:

- At login the addon sends a short manifest (which lists it has, and how new each is).
- Members who hold newer lists send them. The owner sends their own at once; for someone else's list,
  one online member relays it after a short random wait, and the rest stay quiet when they see it.
- Members who are missing lists the newcomer has ask for them.
- Newest timestamp wins. Deleting a list sends a "deleted" marker that spreads the same way.

Messages are split into 230-byte chunks and sent through a rate-limited queue, so a big guild doesn't
trip the game's addon-message throttle. A list is about 300 bytes, so a full sync is light.

The sync trusts the guild: a guildmate with a modified addon could overwrite someone's list. The owner
fixes it by importing again.

## Development

```
make test          # Lua 5.1 tests for the addon, Go tests for the companion
make companion     # dist/MonsterJamBiS-Companion.exe (Windows, amd64)
make addon-zip     # dist/MonsterJamBiS-addon.zip
```

The addon tests (`tests/run.lua`) load the real addon files with a fake game API and a fake guild channel,
and simulate members logging in and out. The companion tests include one that writes `Inbox.lua` and
loads it with the addon's own parser.

Pushing a tag like `v1.0.0` builds both and publishes a GitHub release.

The `## Interface:` number in the TOC is `16001` (game version 1.60.1). If the addon shows as out of date
after a patch, bump it.

### Layout

```
addon/MonsterJamBiS/   the addon
  Codec.lua            string formats (no game API)
  Store.lua            the lists and the item index (no game API)
  Comm.lua             chunking, the send queue and the sync protocol
  Core.lua             start-up, saved data, import, slash commands
  Tooltip.lua, UI.lua  tooltip lines and the window
  Inbox.lua            written by the companion app
companion/             the Windows app (Go, standard library only)
tests/run.lua          addon tests
docs/FORMAT.md         the BiS string and the wire format
```

WoWSims is MIT-licensed; this project links back to it as the WoWSims authors ask.
