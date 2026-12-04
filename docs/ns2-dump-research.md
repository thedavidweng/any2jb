# NS2 cartridge and save dumping: tooling and evidence

Research note, 2026-11-22. Scope: a Switch 2 with `kaiHEN` already installed
through `cpypwn/mac2jb`, reachable over LAN, with an FTP server at
`ftp://<console>:1337/`. Goal: dump one's own game card and save data, and
decide whether `misshexa66/OunceCake` is the right tool.

Everything below is either quoted from a first-party repository/release/issue or
explicitly labelled as code inspection, a user report, or unknown. No Switch
hardware was used for this note.

Evidence labels:

- **Documented** — stated by the project's own README/release/issue.
- **Code** — read from the pinned source tree.
- **User report** — an issue author's observation, not maintainer validation.
- **Unknown** — no first-party evidence found; do not infer from Switch 1.

## Short answer

This first pass records the initial tool assessment. For the workflow recommendation, see [the revised tool recommendations](#2026-11-22-revision-trusted-source-priority-hblist-coverage-and-the-ordering-that-actually-applies). The revision prioritizes Checkpoint for saves and treats KaiDump as experimental.

| Goal on a kaiHEN console | Tool | Output | Status |
| --- | --- | --- | --- |
| Decrypted game-card/ExeFS/RomFS content | [`BlafKing/KaiDump`](https://github.com/BlafKing/KaiDump) 1.0.5, NRO | Extracted tree, TAR, or NUP under `sdmc:/switch/KaiDump/dumps/` | kaiHEN-native; card support fixed in 1.0.4; still experimental |
| Save data export | [`Aster145/JKSV-NS2`](https://github.com/Aster145/JKSV-NS2) 1.0.1, NRO | JKSV backup tree under `sdmc:/JKSV/` | kaiHEN-native, but only the first screen is reported validated |
| Save data export with stronger host-side verification | `SaveKit` (`ns2-savekit`) through an `ns2jb` held-RPC session | Verified folder on the PC; mac2jb adds `manifest.json` | Not a kaiHEN tool; requires a separate `ns2jb --rpc` session |
| Game content through a held `ns2jb` RPC session | `OunceCake` | Read-only FTP tree on port 2121, or `--tar` | Works with `ns2jb`; **no kaiHEN support** |
| "One app for card + saves" | [`flex36ty/switch2-gamevault`](https://github.com/flex36ty/switch2-gamevault) 0.4.5 | NCA copies + save folders under `sdmc:/gamevault/` | Not recommended yet; see assessment |

`OunceCake` is **not** the right tool for this console: it is a PC-side
`ns2jb` client, not a kaiHEN homebrew, and it does not handle save data at all.
It can dump game-card *content* (decrypted ExeFS/RomFS) when attached to a live
`ns2jb` RPC run.

There is **no first-party evidence of a bit-exact game-card image (XCI), card
certificate, ticket, or key dump on Switch 2** in any project reviewed here.
KaiDump and Game Vault produce content-level copies, not card images.

## What the current setup is

`kaiHEN` describes itself as a homebrew environment and minimal CFW for Switch
2. Its README warns that it grants full access to the system, including the
system NAND, and that malicious homebrew can brick the console. It starts HEN
from an acquisition tool; after that, holding **R** while opening a native game
enters hbmenu. ([kaiHEN README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md),
[kaiHEN 20261117.1](https://github.com/ouncebrew/kaihen/releases/tag/20261117.1))

The latest release at the time of writing is **kaiHEN 20261117.1**; its ZIP
contains `bootstrap.bin`, `hbmenu.nro`, `ro/main`, `hen/main`, `game/main`
(nx-hbloader), and `programs/ounceshell.nro` (OunceShell). ([release](https://github.com/ouncebrew/kaihen/releases/tag/20261117.1))

`kaiHEN` itself does not state a supported system firmware in its README. The
`ns2jb` acquisition route used by mac2jb documents **system 23.0.1**,
SmileBASIC 4.4.9 (demo 4.4.6), Node.js 22+, and more than 20 MiB free in the
SmileBASIC save. ([ns2jb README](https://gitlab.com/kurumuz/ns2jb/-/blob/28f03b5895e5569d8fbc35cbed84906b8f0a65b2/README.md),
[mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L7-L11)).
A request for 21.1.0 support is open with no answer. ([kaiHEN #21](https://github.com/ouncebrew/kaihen/issues/21))

`kaiHEN lasts until the Switch restarts` according to mac2jb's flow notes.
([mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L192-L195))

### The port-1337 FTP server

Port **1337** with the SD card at the FTP root matches **OunceShell**, the
VitaShell port shipped in the kaiHEN ZIP. Its FTP server is `mtheall/ftpd`,
modified to listen on 1337 (VitaShell's port) and started with **SELECT/-** in
OunceShell. The kaiHEN release that switched to this server states that the SD
card is at the FTP root. ([OunceShell ftpd README](https://github.com/kurumuz/ounceshell/blob/b2655caf6f8e48084bde84f18c28f834358f8286/switch2/third_party/ftpd/README.md),
[kaiHEN 20261114d](https://github.com/ouncebrew/kaihen/releases/tag/20261114d))

JKSV-NS2 also runs an FTP server on 1337 with the SD root, so if JKSV is open
the same URL may be JKSV's server instead. ([JKSV-NS2 README](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/README.md))

Either way, **this FTP server only exposes the SD card**. It cannot see the
inserted game card's title content or the console's save archives, so it is a
transport for finished dumps, not a dumping mechanism.

## OunceCake

### What it is

`misshexa66/OunceCake` is a **PC-side Node.js tool** that attaches to an
already-running `ns2jb` RPC session and serves a selected title's **unencrypted
romFS and exeFS** over FTP. Its own description: "Tool to dump unencrypted
romFS and exeFS for Switch 2 games, updates and DLC. Supports digital games,
game cards, Switch 2 Editions, etc." It explicitly says it does not provide
system keys or a decryption method; the system mounts the content normally and
the tool pulls it over FTP. ([OunceCake README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md))

`package.json` requires **Node.js >= 22**. ([package.json](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/package.json))

| Aspect | OunceCake |
| --- | --- |
| Host platform | PC running Node.js >= 22; README usage is PC-to-console over LAN |
| Console environment | An existing `ns2jb` held RPC run; **not kaiHEN** |
| Firmware | No statement in OunceCake; inherits `ns2jb` (mac2jb documents 23.0.1, earlier "should also work") |
| Game-card content | Yes: decrypted ExeFS/RomFS of a selected title |
| Save data | **No** |
| Raw XCI / card image | **No** (Cellenseres fork adds encrypted NCA export only) |
| kaiHEN version | **None**; port request is open ([#19](https://github.com/misshexa66/OunceCake/issues/19)) |

### Requirements and firmware

The README's usage requires an `ns2jb` RPC connection:

```sh
node run.cjs --rpc
node ouncecake.cjs <path-to-ns2jb-run>
```

Then pick a title from the CLI prompt; when it prints
`FTP up! ftp://<switch 2 ip>:2121`, connect with an FTP client in
**binary/TYPE I** mode. `--tar` exposes the data as `.tar` files instead of raw
folders. ([OunceCake README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md))

OunceCake does not state a supported firmware itself. It inherits the `ns2jb`
session, whose README documents system 23.0.1 plus SmileBASIC 4.4.9/demo and
Node 22+. `ns2jb` also calls its FS exploit unstable (roughly a 20% success
rate in its own note) and says the repo is for debugging, not as an API.
([ns2jb README](https://gitlab.com/kurumuz/ns2jb/-/blob/28f03b5895e5569d8fbc35cbed84906b8f0a65b2/README.md))

### kaiHEN support: none

OunceCake has **no kaiHEN version support**. A request to port it to kaiHEN is
open and unanswered. ([OunceCake #19](https://github.com/misshexa66/OunceCake/issues/19))

This matters because kaiHEN and an `ns2jb --rpc` session are different
environments. mac2jb's kaiHEN flow closes the entry-point game after HEN starts
and does not retain an `ns2jb` RPC session. ([mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L192-L195))
Using OunceCake means running the `ns2jb` host/RPC route, not the kaiHEN route.

### Game cards: yes, but only content

The storage scan is visible in the engine: it enumerates NCM content storages
`[4, 5, 2]` — internal storage, SD card, and **game card** — and resolves NCM
content metadata. ([engine/content.cjs](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/content.cjs#L24),
[storage labels](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/OunceCakeSession.swift#L6-L12))
So an inserted card title is selectable like a digital title. The README notes
that NSO titles must have been opened recently, otherwise the mount fails.
([OunceCake README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md))

What it produces is a **decrypted content tree**:

- `/base/exefs/`, `/base/romfs/` for the base title, plus update and DLC views
  (`/updates/<version>/...`, `/dlc/<title>/<version>/...`) in the FTP tree.
  ([OunceCake README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md),
  [engine/mounts.cjs](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/mounts.cjs))
- With `--tar`, the same data as `.tar` files.

It does **not** produce an XCI, a card header, a certificate, or a ticket. The
README's disclaimer is explicit that it only pulls files the system already
loads, and it has no keys/decryption. A request for raw NCA export is an open
issue upstream. ([OunceCake #13](https://github.com/misshexa66/OunceCake/issues/13))

The Cellenseres variant used by any2jb adds HTTP/WebDAV on port 8080 and an
**encrypted NCA** export:

```sh
node ouncecake.cjs <held-run-directory> <title-id> --nca --out ./nca-dump
```

Those NCA files remain encrypted; they are not a decrypted game image and not a
card image. ([Cellenseres OunceCake README](https://github.com/Cellenseres/OunceCake/blob/6dfd7750752f8b6c18f2c40b34fdadc628cd9a6e/README.md))

### Saves: no

OunceCake's scope and code are game content only. Its engine opens NCM content
storages and ExeFS/RomFS views; there is no save-data filesystem in the tool.
Save export is a separate tool, `ns2-savekit`, which the same `ns2jb` ecosystem
uses. ([OunceCake engine](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/content.cjs),
[ns2-savekit README](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/README.md))

### Output paths and formats

- No fixed PC output directory: the FTP client chooses where to save the
  downloaded tree. The Switch serves it read-only.
- `--tar` serves one tar stream per selected view for faster transfers.
- Cellenseres variant only: `--nca --out <dir>` writes encrypted `.nca` files
  on the PC; `firmware-dump.cjs --out <dir>` writes firmware titles.
  ([Cellenseres README](https://github.com/Cellenseres/OunceCake/blob/6dfd7750752f8b6c18f2c40b34fdadc628cd9a6e/README.md))

### Ban question

The only related issue is a user asking whether it is bannable; it was closed
without an answer from the maintainer. There is **no first-party statement** on
ban risk for OunceCake, KaiDump, JKSV-NS2 or kaiHEN. Treat online use after
dumping as an unknown risk. ([OunceCake #15](https://github.com/misshexa66/OunceCake/issues/15))

## What mac2jb and any2jb are responsible for

`mac2jb` v0.9.1 is a host-side jailbreak orchestrator. It prepares the SD card,
types the SmileBASIC/CivSwitch/Seedsow commands over USB HID, starts kaiHEN, and
reports the HEN PID. Its README's kaiHEN section contains no dumping step.
([mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L147-L195))

Its developer tools operate only on **already-extracted** data:

- **NSP-Box** packages an already-extracted ExeFS/RomFS snapshot into an NSP and
  "never reads a retail encrypted game or console key".
- **NXFormat** converts an already-decrypted folder or `.nup` into `.nx`.
- **NUP** packs/inspects/verifies/extracts an already-extracted dump.

([mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L254-L266))

So mac2jb is not a dumper. It can install/start the environment and post-process
a dump someone else produced.

`SaveKit` and `OunceCake` remain in mac2jb's advanced tools, but they are
held-RPC tools: the README says the host-only flow can "hold rpc after success"
and only then exposes homebrew/tools, and OunceCake's session code says "only
the current verified host can supply a catalog". ([mac2jb README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L197-L235),
[gui/OunceCakeSession.swift](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/OunceCakeSession.swift#L21-L25))
That is the `ns2jb` route, not the kaiHEN route.

`any2jb` in this repository is a fork pinned to mac2jb **v0.8.2** (the
pre-kaiHEN flow). Its baseline is explicitly `717022b... (v0.8.2)`, and it has
no kaiHEN code or documentation. ([parity-ledger](parity-ledger.md))
It pins Cellenseres OunceCake and ns2-savekit as on-demand plugins, both of
which are held-RPC tools. ([external-projects.md](external-projects.md#on-demand-sub-tool-plugins-never-bundled-in-base-installer))
It is therefore not the tool for a console already running kaiHEN.

## kaiHEN-native tools

### KaiDump (game content)

`BlafKing/KaiDump` is a graphical **title dumper for Switch 2 consoles running
kaiHEN**. It supports Switch 1 and Switch 2 titles, updates, DLC, ExeFS and
RomFS; it "only reads game content and does not modify games or NAND".
([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md))

Requirements and install:

- **kaiHEN 20261117b or newer**.
- Copy `KaiDump.nro` to `sdmc:/switch/KaiDump/KaiDump.nro`.
- Launch from hbmenu.

Flow: select a game → select base/update/DLC content → choose **Extracted**,
**TAR**, or **NUP** → choose **SD**, **FTP**, or **USB** → review and start.
SD output lands under:

```text
sdmc:/switch/KaiDump/dumps/Game title [Title ID]/
```

FTP is read-only and refuses ASCII mode (ASCII/auto would corrupt extensionless
ExeFS files). USB uses an embedded MTP responder. Logs go to
`sdmc:/switch/KaiDump/KaiDump.log`. ([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md))

Cartridge-specific history:

- **1.0.4** is a "Hotfix to fix dumping switch 2 cartridges". It also makes a
  Switch 2 Edition "Game" include both programs (the Switch 1 game in `game/`,
  the Switch 2 Edition program in `game/program1/`), supports DLC stored on game
  cards, and notes that NUP files only contain the Switch 1 game for now.
- **1.0.5** fixes base/update mixing and NUP metadata/icon handling.
  ([1.0.4](https://github.com/BlafKing/KaiDump/releases/tag/1.0.4),
  [1.0.5](https://github.com/BlafKing/KaiDump/releases/tag/1.0.5))

Known limits (documented and user reports):

- Updates are not separate dumps: "Game (base + update)" or "Game card base".
- Some updates fail to open and KaiDump falls back to the base version with a
  warning; users report this for Minecraft 1.26.52 and Ocarina of Time 1.1.1.
  ([KaiDump #5](https://github.com/BlafKing/KaiDump/issues/5),
  [KaiDump #2](https://github.com/BlafKing/KaiDump/issues/2))
- The workaround for a title that fails is to start kaiHEN **through that
  title**, then launch KaiDump from the same hbmenu session. ([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md))
- This is the same underlying limitation tracked in kaiHEN #17: homebrew can
  open a game's ExeFS, but a patched RomFS for a non-running game can fail with
  `2002-6605`, and some update keys are unavailable (`2002-1004`). The only
  workaround in that issue is launching the game with R held and reading
  `OpenDataStorageByCurrentProcess`. ([kaiHEN #17](https://github.com/ouncebrew/kaihen/issues/17))
- KaiDump does **not** export save data; there is no save module in its source
  tree or README.

Output is **decrypted ExeFS/RomFS content**, not an XCI or a card image. NUP is
a package of that content with per-file hashes; it is not an installable
digital game.

### JKSV-NS2 (saves)

`Aster145/JKSV-NS2` is a Switch 2 / kaiHEN port of JKSV, version **1.0.1**,
maintained by 果冻扭扭. It installs to
`sdmc:/switch/JKSV-NS2/JKSV-NS2.nro`; backups stay under `sdmc:/JKSV/`; logs are
written next to the NRO. It offers an FTP server on **1337** with the SD root
while its FTP page is open. ([JKSV-NS2 README](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/README.md))

It is based on upstream JKSV (`d39fd80...`), FsLib and SDLLib, with local
modifications; it is built against libounce commit `9382b1e...` and disables
curl/remote. ([UPSTREAM.json](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/UPSTREAM.json),
[BUILDING-NS2.txt](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/BUILDING-NS2.txt))

The important caveat is validation: the port's own build note says the 1.0.1
build uses IconTest04's icon code and **"已在 Switch 2 上确认首屏正常"** — only
the first screen was confirmed on hardware. It makes no claim that a full save
backup, restore, or all save types were tested on NS2. Treat save export as
experimental until you verify your own title. ([BUILDING-NS2.txt](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/BUILDING-NS2.txt),
[release 1.0.1](https://github.com/Aster145/JKSV-NS2/releases/tag/v1.0.1))

JKSV's local backup defaults to a directory under its work dir (`sdmc:/JKSV`);
a path ending in `.zip` is written as a ZIP instead, and restore accepts either.
The NS2 build keeps the local path while disabling remote/curl. ([ConfigContext.cpp](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/source/config/ConfigContext.cpp#L15-L18),
[backup.cpp](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/source/tasks/backup.cpp#L300-L345))

### SaveKit (ns2jb only)

`ns2-savekit` reads/backs up/restores/modifies save data for any Switch 2 title
"over a live ns2jb session". It lists saves from the save index, including
cartridge saves, and explicitly notes that a cartridge save survives without the
card inserted. Backups go to `saves/<game>/user-<uid>/<timestamp>` and are
hash-verified; writes are fenced by a prior backup and a read-back comparison.
([ns2-savekit README](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/README.md))

It requires a patched `ns2jb` checkout, a held RPC session, firmware 23.0.1 and
SmileBASIC 4 — not kaiHEN. This is the engine behind mac2jb's SaveKit panel,
which adds mac2jb's own preview/confirmation/backup gates. ([ns2-savekit README](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/README.md),
[retained-tools.md](retained-tools.md))

## Game Vault assessment

`flex36ty/switch2-gamevault` advertises "game and save backup/restore, decrypted
backups, USB MTP, FTP and SMB storage". It is a kaiHEN homebrew (NRO), with a
runtime ZIP that includes a **kaiHEN-20261114d-fsipc-v1** bundle and a Windows
launcher for the CivSwitch acquisition. ([Game Vault README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md))

### What the source actually does

**Cartridge path.** `backupCartridge` opens the inserted card through NCM:

- `ncmOpenContentMetaDatabase(..., NcmStorageId_GameCard)`
- `ncmOpenContentStorage(..., NcmStorageId_GameCard)`
- writes `cartridge/base.key.bin`, `base.ncm.bin`, `base.content.bin`
- copies each content as `<content-id>.nca` or `<content-id>.cnmt.nca`
- writes `SHA256SUMS.txt` and finishes with a `COMPLETE.txt` saying
  "Original cartridge archives. Not an installable digital backup."

([cartridge.cpp](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/console/source/cartridge.cpp))

This is an **NCA-level copy of the card's base content plus metadata**, copied
as stored — the code performs no decryption. It is *not* an XCI, not a bit-exact
card image, and not an installable digital restore. The README says cartridge-contained updates/DLC are not
included and cartridge-distribution archives are not supported as installable
digital restores. ([Game Vault README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md))

**Save path.** `saves.cpp` opens the save archive read-only, requires proof that
the selected game process is not running, walks the tree, writes
`save-<id>/files/`, `manifest.txt`, `save-attribute.bin`, `seal.bin`, and can
restore with a recovery snapshot. Backups live under
`sdmc:/gamevault/backups/<title-id>-<tick>/`. This is a real save-data
implementation, not a filename-only feature. ([saves.cpp](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/console/source/saves.cpp))

### Validation status

The project's own text is the best guide:

- "The user confirmed backup now starts; completion and restore are still
  pending."
- "v0.4.5 direct cartridge title/icon lookup still awaits console confirmation."
- "No claim is made for untested firmware versions or a fresh console
  configuration."
- "Restoring game files does not restore licenses or guarantee playability after
  a factory reset. Profile/save backup is not a Nintendo Account/license backup."

([Game Vault README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md),
[CHANGELOG](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/CHANGELOG.md))

Open issues reinforce this:

- Backups larger than 4 GiB fail on FAT32; a 90 MB game worked, a ~25 GB game
  did not. The reporter also says the FTP path still stages on SD, so it hits
  the same limit. ([#2](https://github.com/flex36ty/switch2-gamevault/issues/2))
- SmileBASIC 4 Full/Demo base or update backup fails with "Unsupported content
  type" on v0.4.5. ([#3](https://github.com/flex36ty/switch2-gamevault/issues/3))
- Non-English names are not supported. ([#1](https://github.com/flex36ty/switch2-gamevault/issues/1))

Repository maturity signals: created 2026-11-19, four commits, no license file
reported by GitHub, and a runtime that bundles an **older** kaiHEN
(20261114d-fsipc-v1) rather than the current 20261117.1. ([repo metadata](https://github.com/flex36ty/switch2-gamevault),
[README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md))

### Comparison with mac2jb's OunceCake + SaveKit

| Dimension | OunceCake (misshexa/Cellenseres) | SaveKit (ns2-savekit) | Game Vault 0.4.5 |
| --- | --- | --- | --- |
| Environment | `ns2jb` held RPC | `ns2jb` held RPC | kaiHEN homebrew |
| Card content | Yes, decrypted ExeFS/RomFS | No | Yes, encrypted NCA copy + metadata |
| Raw card image/XCI | No | No | No |
| Saves | No | Yes, verified read/write | Yes, but completion/restore pending |
| Update/DLC | Yes, content views | N/A | Installed update/DLC; card-contained update/DLC excluded |
| Validation | Upstream tool used in mac2jb; issue tracker active | Documented backup gates; hardware use in mac2jb | Self-declared pending; open bugs |
| Extra setup | Node 22 + `ns2jb` RPC | Node 22 + patched `ns2jb` + held RPC | Bundled old kaiHEN + Windows launcher for CivSwitch |
| Redistribution | GPL-2.0 | MIT | No license reported |

Game Vault is not "more mature" than the mac2jb-pinned tools; it is newer and
less validated. For a kaiHEN console it is the only reviewed app that tries to
cover card + saves in one UI, but its own documentation says key paths are
unverified.

## Cartridge dump vs save export

These are different problems with different prerequisites.

### Game-card content dump

Prerequisites:

- kaiHEN running and hbmenu reachable; KaiDump 1.0.5 (or newer) with kaiHEN
  20261117b+.
- The card inserted and recognized; the title appears in KaiDump's catalog.
- Enough free SD space for Extracted/TAR (or use FTP/USB, which do not stage on
  SD). TAR on FAT32 is limited to 4 GiB per file; KaiDump warns about this.
  ([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md))
- For a patched-RomFS title, the game may need to be the title kaiHEN was
  started through; otherwise the update can fail and KaiDump falls back to base.
  ([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md),
  [kaiHEN #17](https://github.com/ouncebrew/kaihen/issues/17))

Risks:

- kaiHEN has full NAND access; a buggy homebrew can brick the console. This is
  the environment's warning, not KaiDump-specific. ([kaiHEN README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md))
- KaiDump itself is read-only and says it does not modify games or NAND.
- No first-party ban statement; online use after dumping is unknown.

Verification:

- Prefer **NUP** if you want a hash inventory; KaiDump hashes every file while
  preparing NUP. Keep `KaiDump.log`.
- Re-dump or compare file counts/sizes against the title's content metadata.
- A successful dump is not proof of emulator compatibility. KaiDump does not
  claim it, and Game Vault explicitly does not guarantee emulator compatibility
  for its decrypted exports. ([KaiDump README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md),
  [Game Vault README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md))

### Save export

Prerequisites:

- The title has a save archive. A game usually needs to be launched once to
  create one; SaveKit's docs note that listing can include saves for titles no
  longer installed or whose card is out.
- The correct account/UID and archive type/rank. SaveKit distinguishes account,
  device and other archives; Game Vault only accepts Account/Device primary
  saves.
- For Game Vault and SaveKit, the game must be closed. Game Vault explicitly
  checks that the process is not running before reading a save.
  ([saves.cpp](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/console/source/saves.cpp))
- A destination with enough space; FAT32 per-file limits apply.

Risks:

- Export is read-only, but **restore is destructive**. SaveKit gates writes with
  a verified backup, preview, and post-write comparison; JKSV-NS2's restore has
  not been validated on NS2 in its own notes.
- Save backups do not include Nintendo Account, licenses, or tickets. Restoring
  a save does not restore a game license or guarantee playability after a
  factory reset. ([Game Vault README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md))
- Save data can be account-bound; restoring to a different account/UID can fail
  or be rejected. SaveKit's restore identity checks and Game Vault's
  `compatibleSaveDestination` enforce types/indices, but they cannot make an
  incompatible account mapping valid.
- JKSV-NS2 validation is limited to the first screen on hardware; treat a
  restore as experimental until you prove it on a disposable save.

Verification:

- SaveKit: retain the export folder including `manifest.json`, and use its
  verify/compare action; a backup failure blocks further mutations for the
  session. ([retained-tools.md](retained-tools.md))
- Game Vault: `manifest.txt` + `seal.bin` + per-file SHA-256; restore code
  re-reads and compares. But the project says completion/restore are still
  pending.
- JKSV-NS2: no published hardware validation for backup/restore; do a restore
  test on a throwaway save/account before trusting a backup.

## Do not infer Switch 1 nxdumptool capabilities

`nxdumptool` is a **Switch 1** tool (now archived/discontinued) that generates
XCI/NSP/HFS0/ExeFS/RomFS, certificates and tickets from Switch 1 game cards and
installed titles. ([nxdumptool](https://github.com/DarkMatterCore/nxdumptool))

No first-party Switch 2 project reviewed here claims:

- a raw XCI or bit-exact game-card image,
- game-card certificate or ticket extraction,
- console/title keys or a decryption service,
- an installable NSP built from a retail card,
- compatibility with nxdumptool's Switch 1 FS assumptions.

kaiHEN says some Switch 1 homebrew that uses libnx and OpenGL/Vulkan can be
recompiled for Switch 2 with `ounce-devkit`, but that is a build-tool statement,
not evidence that nxdumptool or its card-reading paths work on Switch 2.
([kaiHEN README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md))

KaiDump's and OunceCake's outputs are content-level (ExeFS/RomFS) because they
ask the system to mount the title's content. That is a fundamentally different
capability from a card-image dumper. Do not promise XCI/cert/ticket on NS2
without new first-party evidence.

## Practical recipes

These are historical recipes. See [the revised tool recommendations](#2026-11-22-revision-trusted-source-priority-hblist-coverage-and-the-ordering-that-actually-applies) for the updated tool choices.

### A. Dump a game card's decrypted content (kaiHEN)

1. Confirm kaiHEN is at 20261117b or newer (the release you installed through
   mac2jb; 20261117.1 contains the same programs as 20261117b).
2. Copy `KaiDump.nro` to `sdmc:/switch/KaiDump/KaiDump.nro`.
3. Insert the card, hold **R** on a native game to open hbmenu, launch KaiDump.
4. Select the card title. Choose **Game card base** for just the base, or
   **Game (base + update)** if an update is installed and readable.
5. For these retrieval steps, choose **SD** and select **Extracted**, **TAR**, or **NUP**. FTP and USB output go directly to the selected destination.
6. Output is under `sdmc:/switch/KaiDump/dumps/<Game title [Title ID]>/`.
7. Pull it over the existing 1337 FTP (root is SD, so the path is
   `/switch/KaiDump/dumps/...`) or read the SD card.
8. Keep `KaiDump.log`; prefer NUP for a hash inventory. Re-dump if a file count
   or size looks wrong.

If the title fails: start kaiHEN through that title (hold R), then launch
KaiDump from the same hbmenu and retry. If the update still fails, export the
base and record that the update was not included.

### B. Export saves (kaiHEN)

1. Copy `JKSV-NS2.nro` to `sdmc:/switch/JKSV-NS2/JKSV-NS2.nro`.
2. Close the target game.
3. Launch JKSV-NS2 from hbmenu; choose the title and user; create a backup.
4. Backups are under `sdmc:/JKSV/`.
5. Pull `/JKSV/` over the 1337 FTP (if JKSV's FTP page is the server) or copy
   from SD.
6. Before trusting the backup, do a restore test on a throwaway save/account if
   possible. The port's own validation claim is only "first screen works".

If you need SaveKit's stronger backup/verification flow, you must use the
`ns2jb` held-RPC route (see D); it is not available from the kaiHEN environment
described in mac2jb's current README.

### C. Pull files over the existing FTP

Port 1337 is the default for both OunceShell (kaiHEN bundle) and JKSV-NS2, and
both expose the **SD root**. Use binary/passive mode. This is the easiest way
to retrieve `switch/KaiDump/dumps/...` or `JKSV/...` without removing the SD
card. It cannot browse the game card or console saves by itself.

### D. If you deliberately use the ns2jb route instead

1. Run the `ns2jb` host with `--rpc` and complete the SmileBASIC steps; wait for
   the run folder and held RPC.
2. For game content: `node ouncecake.cjs <run-folder>`, select the card title,
   connect to `ftp://<console>:2121` in binary mode, download. Use `--tar` for
   tar streams. This gives decrypted ExeFS/RomFS, not XCI.
3. For saves: use `ns2-savekit` (SaveKit) with the same held run; it produces a
   verified export on the PC. mac2jb's SaveKit panel wraps this with preview,
   backup and post-write verification.
4. Expect the FS exploit to be unstable; `ns2jb` itself says roughly a 20%
   success rate and "for debugging only".

## Unknowns / evidence gaps

- **kaiHEN firmware range**: no first-party support matrix in the kaiHEN
  README. mac2jb documents system 23.0.1 for its `ns2jb` route ("earlier
  versions should also work"), and 21.1.0 support is an open request.
- **JKSV-NS2 save backup/restore on NS2**: only first-screen rendering is
  claimed as hardware-confirmed. No full backup/restore validation was found.
- **OunceCake on kaiHEN**: open feature request; no implementation.
- **Raw XCI / card image / cert / ticket on NS2**: no first-party tool or claim
  found. Treat as unavailable until proven otherwise.
- **Ban risk**: no first-party statement for any of these tools; the only
  related issue was closed without an answer.
- **Save restore across accounts/versions**: documented identity checks exist,
  but no first-party NS2 test matrix. Unknown.
- **KaiDump extracted/TAR integrity**: NUP has hashes; extracted trees do not
  publish a per-file manifest in the README. Re-dump or hash locally.
- **Game Vault cartridge validation**: the project itself says direct
  cartridge title/icon lookup awaits console confirmation and that restore is
  pending; only user reports of small backups exist.

## 中文结论摘要

以下为初版调研结论。备份存档优先使用 Checkpoint，KaiDump 仍属实验工具。请先读[修订建议](#2026-11-22-revision-trusted-source-priority-hblist-coverage-and-the-ordering-that-actually-applies)。

- 你现在的 `kaiHEN` + `ftp://<主机>:1337/` 环境里，1337 是 **OunceShell**
  （kaiHEN 自带，根目录是 SD 卡）或 JKSV-NS2 的 FTP；它只能传 SD 卡文件，
  **不能直接读卡带或主机存档**。
- `misshexa66/OunceCake` 不是 kaiHEN 工具：它是 PC 端 Node 程序，必须挂在
  `ns2jb --rpc` 会话上；官方 issue #19 仍在请求 kaiHEN 支持。它能 dump
  卡带/数字版的**解密 ExeFS/RomFS**（FTP 2121，或 `--tar`），**不能 dump
  存档**，也不产出 XCI/证书/票据。
- 在 kaiHEN 下，卡带内容用 **KaiDump 1.0.5**（要求 kaiHEN 20261117b+）：
  输出到 `sdmc:/switch/KaiDump/dumps/...`，格式为展开目录/TAR/NUP；它是
  解密内容，不是整卡镜像。更新 RomFS 对未运行的游戏可能失败，可尝试用该
  游戏启动 kaiHEN 后重试。
- 存档用 **JKSV-NS2 1.0.1**（kaiHEN 原生）：备份在 `sdmc:/JKSV/`，可从
  1337 FTP 拉取；但该移植目前只声明“首屏正常”，完整备份/恢复未验证。
  想要更稳的校验流程，需要回到 `ns2jb` held-RPC + **SaveKit**。
- `mac2jb` v0.9.1 只负责装/启动 kaiHEN、USB 输入和 SD 准备；它的
  NSP-Box/NXFormat/NUP 只处理“已经导出的”数据，不读零售卡带或密钥。
  `any2jb` 是 v0.8.2 分支，没有 kaiHEN 流程，其 OunceCake/SaveKit 插件同样
  依赖 ns2jb RPC。
- `flex36ty/switch2-gamevault` 虽然同时做卡带和存档，但成熟度不足：作者自己
  说完成/恢复仍待验证，卡带输出是加密 NCA 拷贝而非 XCI，自带的是旧
  kaiHEN 20261114d 包，且有 FAT32 >4 GiB、SmileBASIC 内容类型等 open bug，
  仓库无 license。不建议作为主力。
- 不要把 Switch 1 的 nxdumptool 能力直接套到 NS2：NS2 目前没有第一方证据
  支持 XCI/整卡、证书、票据或 key dump；现有工具都是内容级导出。
- 风险：kaiHEN 有完整 NAND 权限，恶意/错误 homebrew 可致砖；存档恢复是
  破坏性操作；封号风险没有第一方结论。验证时保留日志/哈希，并尽量做一次
  可丢弃存档的恢复测试。

## Sources

| Project | Pinned evidence |
| --- | --- |
| cpypwn/mac2jb | v0.9.1, `c07d90d9e76998432c9f5d14d4b98980ea042151`; [README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md), [release](https://github.com/cpypwn/mac2jb/releases/tag/v0.9.1) |
| ouncebrew/kaihen | `9aa371668e95e29c185bf6d31293aa13a0503a60`; [README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md), [20261117.1](https://github.com/ouncebrew/kaihen/releases/tag/20261117.1), [20261114d](https://github.com/ouncebrew/kaihen/releases/tag/20261114d) |
| kurumuz/ns2jb | `28f03b5895e5569d8fbc35cbed84906b8f0a65b2`; [README](https://gitlab.com/kurumuz/ns2jb/-/blob/28f03b5895e5569d8fbc35cbed84906b8f0a65b2/README.md) |
| kurumuz/ounceshell | `b2655caf6f8e48084bde84f18c28f834358f8286`; [ftpd README](https://github.com/kurumuz/ounceshell/blob/b2655caf6f8e48084bde84f18c28f834358f8286/switch2/third_party/ftpd/README.md) |
| misshexa66/OunceCake | `ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02`; [README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md), [content.cjs](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/content.cjs), [issue #19](https://github.com/misshexa66/OunceCake/issues/19), [issue #15](https://github.com/misshexa66/OunceCake/issues/15) |
| Cellenseres/OunceCake | `6dfd7750752f8b6c18f2c40b34fdadc628cd9a6e`; [README](https://github.com/Cellenseres/OunceCake/blob/6dfd7750752f8b6c18f2c40b34fdadc628cd9a6e/README.md) |
| dougchansan/ns2-savekit | `9d8ba7ff49e2544a8a4fe575a2f05cea90749218`; [README](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/README.md) |
| BlafKing/KaiDump | `11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b`; [README](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/README.md), [1.0.4](https://github.com/BlafKing/KaiDump/releases/tag/1.0.4), [1.0.5](https://github.com/BlafKing/KaiDump/releases/tag/1.0.5) |
| Aster145/JKSV-NS2 | `09ce3cee396715f357b5dca73f109a3de27e237b`; [README](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/README.md), [BUILDING-NS2](https://github.com/Aster145/JKSV-NS2/blob/09ce3cee396715f357b5dca73f109a3de27e237b/BUILDING-NS2.txt), [v1.0.1](https://github.com/Aster145/JKSV-NS2/releases/tag/v1.0.1) |
| flex36ty/switch2-gamevault | `419b0d58d2f2d9b59a435a863826ec962340408f`; [README](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/README.md), [cartridge.cpp](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/console/source/cartridge.cpp), [saves.cpp](https://github.com/flex36ty/switch2-gamevault/blob/419b0d58d2f2d9b59a435a863826ec962340408f/console/source/saves.cpp) |
| DarkMatterCore/nxdumptool | archived Switch 1 tool; [README](https://github.com/DarkMatterCore/nxdumptool) |
| any2jb local docs | [parity-ledger](parity-ledger.md), [external-projects](external-projects.md), [retained-tools](retained-tools.md) |

---

# 2026-11-22 revision: trusted-source priority, hblist coverage, and the ordering that actually applies

**Dated 2026-11-22.** This section supersedes conflicting recommendations above.
Where it disagrees with an earlier section, this section wins.

**Source priority used here, highest first:**

1. [Switch 2 Homebrew List](https://ouncebrew.github.io/hblist/), source
   [`docs/index.md` @ `5167832`](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md)
   (commit `5167832666f16ff0d4b36923b90efcecb720ab2a`, 2026-11-15).
2. The upstream that mac2jb itself points at: mac2jb v0.9.1 README at
   [`c07d90d9`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md)
   and the revisions pinned in its own manifests.
3. A tool's official README/release **only** when (1) or (2) links it directly.
4. Earlier sections of this note, community reports, and ad-hoc GitHub searches:
   background only, not authority.

Consequence: a tool not reachable from (1) or (2) is no longer on the
recommended path, even if it works.

## 1. What hblist actually covers on kaiHEN

The list has 28 entries at `5167832` (Tools / Games / Streaming / Emulation /
Fun / Media). Its prerequisites page requires firmware 23.0.1 plus "a copy of
KaiHEN" and lists Civilization VII (Switch 1, 1.0.0) as an accepted entry
point. ([hblist](https://ouncebrew.github.io/hblist/),
[index.md](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md))

| Goal on this console | hblist-listed tool | Verdict |
| --- | --- | --- |
| Export a save archive | [Checkpoint](https://github.com/wowilookgood/Checkpoint) (wowilookgood fork) | The only listed save tool; backup is hardware-validated |
| Export decrypted ExeFS/RomFS of an installed or card title | **none** | No listed tool does this |
| Move files off the SD card | OunceShell (bundled), [FTPD Plugin](https://github.com/NerdsMcGee/kaihen-ftpd-plugin) | Transport only, not a dumper |

Evidence for "none" for content: `docs/index.md` contains no occurrence of
`dump`, `ExeFS`, `RomFS`, `NSP`, `NUP`, or a content-extraction tool; the list has
never contained one (`git log -S KaiDump -- docs/index.md` and
`git log -S JKSV -- docs/index.md` on the cloned repo return no commits), and
none of PRs #1–#18 proposes a dumper. The other "Tools" entries are save
editors and a gallery: PKSM (Pokémon saves) and NXGallery (captures).

### Checkpoint, the listed save tool

- Unofficial Switch 2 build of Checkpoint 5.3.0 (upstream `740f221`), repository
  `wowilookgood/Checkpoint`, tag **v5.3.0-switch2-1**, commit
  [`9872496`](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md),
  published 2026-11-14, asset `Checkpoint-hen.nro` (21,280,085 bytes).
- Install: copy `Checkpoint-hen.nro` to `/switch/`. Working path is the Switch
  one, `sdmc:/switch/Checkpoint`; backups under
  `sdmc:/switch/Checkpoint/saves/<title id> <game title>`; logs under
  `sdmc:/switch/Checkpoint/logs`. ([fork README](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md),
  [upstream Switch paths](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L127-L135))
- Hardware validation, verbatim: "Checked on the console under an earlier
  pre-release of the HEN, last on 2026-11-13: the UI draws, every save on the
  console is listed, and a backup of one title is byte-identical to a reference
  copy of that save. On the build for release 20261113 (2026-11-14): it opens,
  lists the saves and makes a backup."
- Explicitly **not** checked yet on NS2: restore, docked mode, scripts, wireless
  transfer, and the FTP, MTP and HTTP log servers. Read that as: backup is
  validated, restore is not, and do not rely on Checkpoint's own FTP on this
  console.
- Title names/icons use a newer `ns` call because Switch 2 titles need it. A
  title `ns` cannot describe is listed by title ID with a placeholder icon — so
  a missing name is not a failure.

## 2. KaiDump and JKSV-NS2 under the new priority

- **JKSV-NS2 v1.0.1** (`Aster145/JKSV-NS2`, commit `09ce3cee`) is **not in
  hblist**, not in mac2jb's README or credits, and its own build note only
  confirms the first screen. It is superseded by Checkpoint, which is listed
  and has a byte-identical backup claim. Do not put it on this console unless
  you need a capability Checkpoint lacks; its extra value was the 1337 FTP page,
  which is redundant with OunceShell.
- **KaiDump 1.0.5** (`BlafKing/KaiDump`, `11c0f95c`) is likewise absent from
  hblist and from mac2jb v0.9.1 (no README, credits, or code reference;
  `rg -i kaidump` over the pinned tree finds nothing). It remains the only
  kaiHEN-native decrypted-content dumper found in the earlier research, but
  under this priority it is an **out-of-list, unendorsed tool**.
- Honest statement of the gap: **as of 2026-11-22 there is no
  hblist- or mac2jb-endorsed way to produce decrypted ExeFS/RomFS from an
  installed or card title on this console.** A content dump is a
  self-supported action; back up and verify saves first.
- Correction to the older text: mac2jb v0.9.1's README no longer documents
  OunceCake. The app still ships `OunceCakeSession.swift` and
  `integrations/mintbrew-ouncecake`, but it stays a held-RPC (`ns2jb`) tool, not
  kaiHEN. The earlier "not for this console" conclusion stands.
- Version nuance: mac2jb **v0.8.2** did expose a Civilization VII **FS
  jailbreak** button (`civSwitchFSStartSection`, calling `civFS.start`) for
  SaveKit/OunceCake. Current v0.9.1 retains the model and attachment code but
  no longer contains that section or a `civFS.start` call. That was a real,
  separate held-RPC route, but its old instructions do not apply to the
  current UI or turn OunceCake into a kaiHEN-native tool. The 2026-11-22
  appendix shows the exact CLI start plus the v0.9.1 "Connect to open RPC"
  attach path, and why a semi-untethered kaiHEN trigger blocks it.
  ([v0.8.2 UI](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift),
  [v0.9.1 UI](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift))

## 3. NSP-Box, NUP, NXFormat: inputs, outputs, verification, limits

| Tool | Pinned source | Input | Output | Verification | Hard limits |
| --- | --- | --- | --- | --- | --- |
| NSP-Box | `smarkyie/NSP-Box` `ea25556` (MIT), adapted in mac2jb | Extracted `exefs/` + `romfs/` snapshot | `.nsp`, PFS0 | Post-build verify + `*.nsp.report.json` | 32 GiB; ~input + 2% + 32 MB; no overwrite; Game tab does not merge updates/DLC |
| NUP | `a55uka/nup` `a4840f06` | Extracted `base/`, `updates/<ver>/`, `dlc/<id>/<i>/` | `.nup`, per-file zstd | Structure + TOC hash + per-file SHA-256 | No overwrite; deterministic; no encryption |
| NXFormat | `fab918/nxformat` V1.0.4 | Decrypted DNSP/DXCI, extracted folder, or `.nup` | `.nx` | `nxconvert verify`, CRC-32C reads | No decryption; format check is not boot compatibility |

### NSP-Box (emulator packager)

Upstream is `smarkyie/NSP-Box` at
[`ea25556f`](https://github.com/smarkyie/NSP-Box/blob/ea25556fdf88f3368d5cadf049a0558afcfaa5a4/README.md)
(MIT). mac2jb pins that revision in
[`integrations/nsp-box/provenance.json`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/nsp-box/provenance.json)
and re-checks the sha256 of every included file at run time; the adaptation
excludes the Windows emulator patch and the Tk GUI.

- **Input**: an *already extracted* snapshot. Required shape is
  `exefs/main` + `exefs/main.npdm` (+ `rtld`, `sdk`, `subsdk*` as present) with
  a non-empty `romfs/`. Accepted layouts: a direct snapshot folder, `base/` plus
  `updates/<decimal>/`, or `updates/` alone. Selecting an `exefs`/`romfs` folder
  is reparented to its parent. Linked files/folders are rejected, the NPDM must
  be a main application (patch bit `0x800` rejected), and the title ID comes
  from `main.npdm`.
- **Output**: `.nsp` only — a PFS0 container with Program, Control and Meta NCAs
  (Data + Meta for DLC), uncompressed. Existing files are never overwritten;
  output streams to the destination and a cancelled build is removed.
- **Verification**: verify-after-build is on in mac2jb, plus the report file.
  The upstream README is explicit that verification "checks package integrity,
  not booting or gameplay".
- **Limits** (upstream README): packages up to 32 GiB; allow about input size
  plus 2% plus 32 MB of free space; the Game tab "does not merge separate
  updates or DLC"; DLC is a separate RomFS-only package; encrypted NSP/XCI
  inputs, decryption, compressed ROM packages, multi-program applications,
  patch-only/BKTR data, and authenticated cartridge reconstruction are out of
  scope; it "does not create XCI files".
- **Not installable**: "Outputs are unsigned plaintext emulator repacks; this
  does not make them authenticated retail-console packages. Loading depends on
  the emulator's plaintext-content support." Keep the companion `main.npdm` and
  report for emulators that need external metadata.

### NUP (archival container)

Upstream `a55uka/nup`, pinned by mac2jb to commit
[`a4840f06`](https://github.com/a55uka/nup/blob/a4840f06c94ddeb414eea5b33c9704ffe995f11c/README.md)
in
[`packaging/NUP-source.json`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/packaging/NUP-source.json):
codeload ZIP sha256 `b2fea8a9…`, sha256 for all 11 `tools/nup` modules, and the
zstandard 0.25.0 wheel sha256 `a1a4ae2d…`. mac2jb fetches that exact commit
only after "Get pinned NUP source" and re-verifies it before each run.

- **Input**: an extracted dump discovered by *directory layout* — `base/`
  (with `exefs/` and/or `romfs/`), `updates/<decimal version>/`,
  `dlc/<16-hex title id>/<index>/`, a bare content dir (single base), or
  `updates/` without base (flagged `standalone_update`). Anything else under
  `dlc/` is skipped.
- **Output**: `.nup`; each file zstd-compressed at level 3 and stored raw when
  it would not shrink; metadata carries title ID, name, publisher, display
  version, icons, and a build ID derived from `exefs/main`. Refuses to overwrite
  an existing file.
- **Verification**: `nup verify` = structure + TOC hash + per-file SHA-256
  recompute (`--fast` skips hashing); exit codes 0 ok / 1 failed / 2 malformed.
  `info --tree`, `list`, `extract`, and `edit` are also available.
- **Limits**: container only — no encryption or decryption; dump-tool `.listing`
  files are excluded unless `--keep-listings`; the update folder must be a
  *complete* mounted filesystem, not a set of differences.
- **Determinism**: "Output is deterministic for a given dump and zstd version" —
  this plus per-file hashes is what makes it a good archival master.

### NXFormat / NXConvert (optional, newer)

Pinned in
[`packaging/NXFormat-source.json`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/packaging/NXFormat-source.json)
to `fab918/nxformat` release **V1.0.4**: macOS universal tarball sha256
`a91cd724…`, `bin/nxconvert` sha256 `80a7123b…`, with the archive hash taken
from the release `SHA256SUMS`.

- **Input**: decrypted **DNSP/DXCI**, extracted folders, or an existing NUP
  (`nxconvert pack-nup game.nup game.nx --platform switch2`). ([V1.0.4 README](https://github.com/fab918/nxformat/blob/V1.0.4/README.md))
- **Output**: `.nx`, with several updates/DLC in one archive, incremental
  `add`/`remove`, block-level dedup, and an optional recipe to rebuild the
  original package bytes (on by default).
- **Verification**: `nxconvert verify`; CRC-32C on every read plus full-archive
  checks.
- **Limits**: "NXConvert does not decrypt anything"; and "format validation
  alone does not establish game compatibility". Not a console installer.

### Long-term preservation choice

- **NUP is the archival master.** One file, base + updates + DLC, deterministic
  output, per-file SHA-256, packable and re-verifiable offline by mac2jb, and it
  is the native import path for NXConvert.
- **`.nx`** if you want incremental updates, block dedup, and the optional
  rebuild-to-original recipe. Same category: a decrypted-content container.
- **NSP only for emulator play.** NSP-Box says directly that it is an unsigned
  plaintext repack, so treat "install on console" as unavailable.
- **Updates and DLC**: yes for NUP/NX (both package all three kinds). No for
  NSP-Box: the Game tab does not merge updates or DLC, so preserving them means
  a complete update snapshot plus a separate DLC package.
- **Installability and emulation are not defaults.** None of the three carries
  tickets, licenses, or console authentication; a successful verify proves
  integrity only.

## 4. Do you still need Civilization VII "Load Game"?

**No — not while this session is alive.**

- kaiHEN "lasts until the Switch restarts", and mac2jb's flow tells you to "close
  the entry-point game normally" after HEN starts. HEN and OunceShell's FTP do
  not depend on Civ VII afterwards. ([mac2jb v0.9.1 README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L192-L195))
- The **Semi-untethered · experimental** option "installs a persistent kaiHEN
  trigger. later **Load Game** launches can run without the Mac host." It removes
  the *Mac*, not the Load Game launch: the trigger still fires from a Civ VII
  Load Game.
- So a Load Game launch is needed only when HEN is gone:
  - after a reboot, power loss, or HEN crash / explicit HEN exit;
  - when a specific title must have HEN started *through it* (the KaiDump /
    `2002-6605` RomFS workaround from the earlier section);
  - when you are re-installing or updating the HEN itself.
- Neither case applies to a Checkpoint save backup or to pulling files over the
  existing FTP. Opening hbmenu with **R** does not launch the game, so the
  backup flow does not need Civ VII at all.
- Corollary: do the backup first, and **do not reboot** until it exists on the
  Mac in two verified copies.

## 5. Exact order: back up first, dump second

Nothing below overwrites a save. Restore is the only destructive operation and
is not part of this flow.

Pre-checks: free space on `sdmc:`, console on the same LAN, FTP client in
binary/passive mode.

1. **Leave kaiHEN running.** Confirm the transport: OunceShell (bundled in the
   kaiHEN ZIP) → **SELECT/-** → `ftp://192.0.2.10:1337/`, root = `sdmc:/`.
   If you use `kaihen-ftpd-plugin` instead, it is port **5000**, passive only,
   with no authentication. Use a trusted or isolated network and stop the service after the transfer. JKSV's 1337 server is no longer in this path.
2. Upload `Checkpoint-hen.nro` (v5.3.0-switch2-1) to
   **`sdmc:/switch/Checkpoint-hen.nro`**. Copy the SD card directly if the
   client mangles the file.
3. **Close the game.** Its save must not be mounted. (Safe practice; the fork
   README does not state it.)
4. Open hbmenu: hold **R** while opening a native game. This does not start the
   game.
5. Launch Checkpoint → select Civilization VII (or the title ID entry if `ns`
   cannot name it) → create a backup.
6. Output: `sdmc:/switch/Checkpoint/saves/<title id> <game title>/<backup>/`;
   logs in `sdmc:/switch/Checkpoint/logs/`.
7. Take a second Checkpoint backup while the save is unchanged. Copy both backup folders to separate off-console directories over FTP in binary mode, and keep the logs separately. Compare the folders by relative file path and SHA-256 digest before treating the two copies as verified.
8. **Only now** consider a content dump. No trusted kaiHEN-native tool exists
   (section 2). If you knowingly use KaiDump 1.0.5: NRO at
   `sdmc:/switch/KaiDump/KaiDump.nro`, output
   `sdmc:/switch/KaiDump/dumps/<Game title [Title ID]>/`, log
   `sdmc:/switch/KaiDump/KaiDump.log`; the same paths over FTP are
   `/switch/KaiDump/dumps/...` and `/switch/KaiDump/KaiDump.log`. Choose **NUP**
   as the dump format for hashes; Extracted/TAR staged on FAT32 hits the 4 GiB
   per-file limit. KaiDump's extracted combined-game layout is `game/`, not the
   reference packer's `base/` layout, so do not blindly repack that root with a
   different NUP implementation.
9. If the dumper already produced NUP, use mac2jb's NUP **Info/List/Verify**
   controls on that file; do not pack it a second time. For an OunceCake-style
   extracted `base/updates/dlc` tree, use **Pack and verify NUP** to create the
   archival master. Add `nxformat` only if you want `.nx`. Use **NSP-Box** only
   for emulator play, and keep the companion `main.npdm`/report for unpatched
   emulators.
10. Keep two copies plus hashes. Do not restore from Checkpoint until both
    copies exist and agree; its restore is untested on NS2 by its own author.

## Unknowns added by this revision

- No hblist- or mac2jb-endorsed decrypted-content dumper exists as of
  2026-11-22. The content-dump step has no trusted tool.
- Whether KaiDump 1.0.5 still works on kaiHEN 20261117.1 at firmware 23.0.1 —
  unknown; the 1.0.4 cartridge fix may or may not still hold.
- Checkpoint on NS2: restore, docked mode, scripts, wireless transfer, and its
  FTP/MTP/HTTP servers are untested; only one title's backup was confirmed
  byte-identical.
- Whether Checkpoint handles a cartridge-derived Switch 1 save (Civ VII) with
  the same fidelity — first-party claim is only "every save on the console is
  listed".
- Console installability of NSP/NUP/NX: NSP is explicitly not a retail package;
  none of the three carries tickets or licenses.
- Emulator boot compatibility for any built package: not guaranteed by any of
  the three tools.

## Sources added by this revision

| Source | Pin |
| --- | --- |
| ouncebrew/hblist | [`5167832`](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md) (2026-11-15); [site](https://ouncebrew.github.io/hblist/) |
| wowilookgood/Checkpoint | [`9872496`](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md), tag v5.3.0-switch2-1 (2026-11-14), asset `Checkpoint-hen.nro` |
| NerdsMcGee/kaihen-ftpd-plugin | [README](https://github.com/NerdsMcGee/kaihen-ftpd-plugin/blob/main/README.md) (port 5000) |
| smarkyie/NSP-Box | [`ea25556f`](https://github.com/smarkyie/NSP-Box/blob/ea25556fdf88f3368d5cadf049a0558afcfaa5a4/README.md); mac2jb [provenance.json](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/nsp-box/provenance.json) |
| a55uka/nup | [`a4840f06`](https://github.com/a55uka/nup/blob/a4840f06c94ddeb414eea5b33c9704ffe995f11c/README.md); mac2jb [NUP-source.json](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/packaging/NUP-source.json) |
| fab918/nxformat | [V1.0.4 README](https://github.com/fab918/nxformat/blob/V1.0.4/README.md); mac2jb [NXFormat-source.json](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/packaging/NXFormat-source.json) |
| cpypwn/mac2jb | v0.9.1 = [`c07d90d9`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md), 2026-11-21 |
| ouncebrew/kaihen | [20261117.1](https://github.com/ouncebrew/kaihen/releases/tag/20261117.1) |

## 中文摘要（2026-11-22 修订）

- 来源优先级改为：hblist → mac2jb 自身 pin 的 upstream → 其直接链接的工具官方
  README。不在这条链上的工具不再进推荐路径。
- hblist 共 28 项，**没有任何工具能导出解密的 ExeFS/RomFS**；唯一相关的是
  **Checkpoint（wowilookgood 分支）**，负责存档。它已实机验证到"列出全部存档、
  一个标题的备份与参考副本逐字节一致"；恢复、FTP/MTP 等未验证。备份路径
  `sdmc:/switch/Checkpoint/saves/<title id> <game title>`。
- **JKSV-NS2 应被 Checkpoint 取代**（不在 hblist，也没被 mac2jb 引用）。
  **KaiDump 不在 hblist、也不在 mac2jb**，因此降级为"列表外、自行承担风险"；
  它仍是目前唯一发现的 kaiHEN 原生内容导出器，但可信来源里没有任何内容导出
  方案——这个缺口要如实承认，而不是拿列表外工具补上。
- mac2jb 的 NSP-Box/NUP/NXFormat 只处理**已导出**的数据：NSP-Box 输入
  `exefs/main`+`main.npdm`+`romfs`，输出未签名明文 NSP（仅兼容模拟器，32 GiB
  上限，不合并更新/DLC，不出 XCI）；NUP 支持 `base/updates/dlc` 布局，逐文件
  SHA-256，确定性输出，最适合长期保存；NXFormat V1.0.4 输入 DNSP/DXCI、目录或
  NUP，输出 `.nx`，可增量更新并保留"重建原始字节"配方。**三种都不可安装到
  零售机**，也都不能保证模拟器可启动。
- **现在不需要再进文明 VII 的 Load Game**：kaiHEN 一直活到重启，FTP 也不依赖该
  游戏。semi-untethered 只是把触发点做进存档，仍然要靠 Load Game 触发，只是
  不再需要 Mac。只有重启/断电/HEN 丢失，或某个标题必须"从它进入 HEN"时才需要
  再 Load Game。
- 顺序固定为：保持 HEN 与 FTP → 装 Checkpoint → 关游戏 → 备份 → 经 1337 FTP
  取回并校验两份 → 才考虑内容 dump → Mac 上打 NUP 并 verify。全程不做恢复，
  恢复是唯一的破坏性操作。
- 未知项：KaiDump 在新版 kaiHEN/23.0.1 上是否仍可用；Checkpoint 对卡带来源的
  Switch 1 存档是否同样完整；Checkpoint 恢复/自带 FTP 在 NS2 上均未验证。

---

# 2026-11-22 appendix: CivSwitch FS → OunceCake → NUP

**Dated 2026-11-22. Scope:** the console already has kaiHEN running and the
CivSwitch persistent trigger save already installed. This section asks whether
the CivSwitch **filesystem (FS) held-RPC** route can feed OunceCake without
SmileBASIC, what the current mac2jb exposes, and how to hand the result to
mac2jb's NUP packer. No console operation was performed for this note.

Pins used here: mac2jb **v0.9.1** =
[`c07d90d9`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md)
(2026-11-21); mac2jb **v0.8.2** =
[`717022b8`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md);
the bundled FS engine is `civswitch-kit`
[`5410c7ff`](https://gitee.com/mza1010/civswitch-kit/blob/5410c7ffd61aebc103d988c762a9af785213c64b/README.md)
(v1.0.3, 2026-11-13); the Civ7 OunceCake is
`BlafKing/OunceCake-Civ7`
[`a645d488`](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/README.md).

## A1. It is independent of SmileBASIC, but it is not "no game"

**Yes, the FS acquisition is a separate route.** [Code] The Mac-side wrapper
starts `engine/run.cjs --target civ7 --rpc <Mac IPv4>`, with
`NS2_TARGET=civ7`; nothing in that path sends a SmileBASIC bootstrap, `LOAD`,
`RUN`, or `REMOVE` command.
([fs-host.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L264-L267))

What it does require:

| Requirement | Evidence |
| --- | --- |
| Civ VII Switch 1 physical cart, v1.0.0, in-game loader on TCP **9026** | civswitch-kit README §1 and §7 ([pinned](https://gitee.com/mza1010/civswitch-kit/blob/5410c7ffd61aebc103d988c762a9af785213c64b/README.md)) |
| **Load Game** on a loader-only save until it prints `Awaiting payload at <console-ip>:9026` (see the semi-untethered caveat below) | same README §7; fs-host waits up to 5 min and says "Open Load Game on the Switch" ([fs-host.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L200-L224)) |
| Console IPv4 **and** Mac IPv4 | fs-host usage `SWITCH_IPV4 MAC_IPV4 RUNTIME_ROOT`; the Mac address is written into `civ_bridge.js`'s `PC_IP` placeholder and passed to `--rpc` ([fs-host.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L36-L45), [usage](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L321-L331)) |
| **4/4 + held RPC** | the monitor marks held only on the engine line `4/4 verified.`; `verifiedRun` then requires `result.target === 'civ7'`, `result.fs.verified`, `result.fs.retainedEndpoint.ready`, and `result.rpc.state === 'listening'` ([fs-host.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L119-L142)) |
| Same LAN; wired on both ends is what the upstream kit asks for | civswitch-kit README §2 |

The four stages are **1/4 Checking the console → 2/4 Acquiring FS memory →
3/4 Starting the native helper → 4/4 Running the FS demo**; only then does the
engine print `4/4 verified … RPC and FS memory endpoint remain live` and hold.
([pipeline.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-kit/port/engine/switch2/pipeline.cjs#L155-L160),
[run.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-kit/port/engine/run.cjs#L569-L575))
"4/4" is four pipeline stages, not four independent proofs; the upstream kit
reports roughly a **30% canary hit rate per boot**, with reload/retry expected.

The existing persistent trigger is **reused**, not reinstalled. Do not run
`install-persistent.cjs`, the Switch 1 installer, or mac2jb's "Install boot
trigger" again for this route; the FS wrapper only stages a copy of the pinned
port, patches the Mac IP into its bridge, and sends that bridge to the loader.

**Critical for this console: "semi-untethered" is a different boot.** The
v0.9.1 semi-untethered option installs **CivSwitchFS-kaiHEN**, whose own README
says "All subsequent starts of Civ 7 will automatically acquire FS then run
kaiHEN" and "RPC was fully removed".
([upstream README](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/README.md#L1-L12),
[auto-run line](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/README.md#L60-L70))
That image is a chained FS + kaiHEN boot, not a loader waiting for a Mac
payload, and it exposes no ns2jb retained endpoint for OunceCake to attach to.
The `fs-host.cjs` route therefore assumes a **loader-only** Load Game. If your
Load Game goes straight into CivSwitchFS/kaiHEN, `--wait-for-loader` will time
out; do not send a second FS payload into that boot. A boot where the chain
already ran is dirty for this purpose even if the loader later prints
`Awaiting payload` again. Do not reinstall the trigger. The only non-reinstall
way to obtain a clean loader-only session is a normal restart followed by
sending the CivSwitch loader through the game's chat screen (mac2jb's first-time
setup) while **skipping** the trigger install; that is the 20–25 minute USB HID
transfer. Otherwise OunceCake is not reachable on this console state, and the
honest fallback is Checkpoint for saves, not a downgrade.

## A2. OunceCake in that held session

**v0.9.1 UI (code inspection).** When the attached profile is
`civswitch-fs`, the OunceCake row shows exactly one launch choice: **FTP on
Switch**. WebDAV and "FTP on this Mac" are absent, and the host rejects
`mode=webdav` for this profile ("CivSwitch OunceCake offers direct FTP only").
([ContentView](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L2780-L2828),
[gui-attach.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-attach.cjs#L846-L851))

The rest of the row is: IPv4 field → **FTP on Switch** → game picker →
**Open selected game** → displayed `FTP on Switch ftp://<console>:2121/` with
**Copy**.
([same](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L2789-L2825))

- Port **2121**, no username/password, **read-only**, binary/TYPE I.
- The server runs **on the console in the Civ VII process** (`deployCiv7Ftp`),
  not on the Mac. The host enforces `mode='civ7-ftp'`, `ftpURL ===
  ftp://<console>:2121/`, and no HTTP URL.
  ([gui-ouncecake-civ7.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-ouncecake-civ7.cjs#L136-L145),
  [gui-attach.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-attach.cjs#L281-L286))
- `--tar` is an upstream CLI option; the mac2jb UI calls `prepareGame` with
  `tar:false`.

**FTP tree (Civ7 fork), not the older ns2jb layout.** `prepareGame` builds one
view per package/content section with a `program/<index>` level:

```text
/base/program/<n>/{exefs,romfs,logo,meta,control,manual,legal}
/updates/<decimal version>/program/<n>/...
/dlc/<16-hex content title>/<version>/base/program/<n>/...
/dlc/<16-hex content title>/<version>/updates/<decimal patch>/program/<n>/...
```

[Code] `/base` and `/updates/<version>` are mounted at
`prefix + '/program/' + programIndex`; DLC media uses
`/dlc/<contentTitle>/<version>/base`, and DLC data patches add
`/updates/<patch version>` beneath it.
([mounts.cjs](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/engine/mounts.cjs#L700-L705),
[mounts.cjs](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/engine/mounts.cjs#L756-L795),
[buildIndex](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/engine/mounts.cjs#L390-L430))
Storage labels are `2 = Game card`, `4 = Internal`, `5 = SD`.
([OunceCakeSession](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/OunceCakeSession.swift#L3-L12))

**v0.8.2 differs in three important ways.** Its FS session had a public
**Start jailbreak** button; its OunceCake is the Cellenseres standard variant
(pin `6dfd775`), with the row offering **WebDAV** and **FTP on this Mac**, not
the Civ7 in-console FTP; and it has no `vendor/OunceCake-Civ7` or
`gui-ouncecake-civ7.cjs`.
([v0.8.2 ContentView](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift#L1002-L1014),
[v0.8.2 OunceCake row](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift#L2369-L2409),
[v0.8.2 pin](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-ouncecake.cjs#L1-L12))
The Cellenseres README for that pin says "keep SmileBASIC and the runner open"
and is built on "our ns2jb variant", so v0.8.2's FS button plus OunceCake is
not the same product as v0.9.1's Civ7 FTP path.
([Cellenseres README](https://github.com/Cellenseres/OunceCake/blob/6dfd7750752f8b6c18f2c40b34fdadc628cd9a6e/README.md))

## A3. There is no public start button in v0.9.1 — but the official CLI remains

**No public UI entry.** v0.9.1 still ships `CivSwitchFSModel.swift`, the
`civSwitchFSSession` view, and `integrations/civswitch/fs-host.cjs`, but there
is **no `civFS.start(...)` call site** in the Swift sources. The view can be
shown only when `civFS.isRunning || civFS.phase == .failed`; since nothing can
move the model out of `.idle`, it is unreachable from the UI.
([ContentView](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L185-L186),
[view](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L1116-L1129),
[model](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/CivSwitchFSModel.swift#L24-L45))
This is consistent with v0.9.0's release note "make kaiHEN the main jailbreak
flow"; v0.8.0 had added the FS path.
([v0.9.0](https://github.com/cpypwn/mac2jb/releases/tag/v0.9.0),
[v0.8.0](https://github.com/cpypwn/mac2jb/releases/tag/v0.8.0))

**Exact command (source-derived, not guessed).** The first-party wrapper has a
fixed usage string and is present in the app runtime manifest:

```sh
# R = the runtime root of the currently open mac2jb v0.9.1 session
#     ~/Library/Application Support/mac2jb/Sessions/<UUID>/
"$R/node" "$R/integrations/civswitch/fs-host.cjs" <NS2_IPV4> <MAC_IPV4> "$R" --wait-for-loader
```

It stages `$R/runs/civswitch-fs-<16 hex>/port`, spawns
`node .../port/engine/run.cjs --target civ7 --rpc <MAC_IPV4>`, waits for the
loader on 9026 when `--wait-for-loader` is present, sends the bridge, verifies
the 4/4 held proof, and prints a `MAC2JB_CIVSWITCH_FS {"type":"held-ready",…,
"runPath":"…"}` line. It holds until SIGINT/SIGTERM.
([usage](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L321-L331),
[stage/spawn](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L36-L45),
[held](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L278-L290))
`$R` comes from `Runtime.prepare`, which creates a fresh
`Application Support/mac2jb/Sessions/<UUID>` per app launch.
([Runtime.swift](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/Runtime.swift#L56-L67))

**Then give the held run back to the app.** v0.9.1 has an official attach path:
**Console & Developer Options → RPC already held → "Existing session or run
folder" → "Connect to open RPC"**, or **"Find open RPC"**. The app re-verifies
the staged tree, the `civ7` connection, the retained endpoint, and then shows
the normal post-run homebrew panel — including the CivSwitch-only **FTP on
Switch** OunceCake button and SaveKit. This is the conservative way to recover
the removed start button without downgrading or writing a custom native client.
([SessionModel.attachExistingRPC](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/SessionModel.swift#L861-L872),
[ContentView RPC already held](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L2008-L2022))

`Find open RPC` scans the same `Sessions` tree for
`runs/civswitch-fs-*/port/engine/runs/switch2-*` with a verified `result.json`;
a CLI-started wrapper under the app's runtime is discoverable, but waiting for
`held-ready` first is simpler.

**Pure-CLI alternative for OunceCake only.** Use the upstream tool, not
mac2jb's `gui-ouncecake-civ7.cjs` standalone:

```sh
node ouncecake.cjs "<run folder>" [title-id] [--tar]
```

That is upstream's documented usage and it accepts the `Run folder:` printed by
the engine. mac2jb's `gui-ouncecake-civ7.cjs` expects an app-issued attachment
manifest for a Civ run (its `validateRun` goes through `gui-homebrew.cjs`), so
run it only under the app attach flow, or use the upstream CLI instead.
([OunceCake-Civ7 README](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/README.md),
[ouncecake.cjs usage](https://github.com/BlafKing/OunceCake-Civ7/blob/a645d48802146c2d0da23da19efadb74b66c117f/ouncecake.cjs#L10-L14),
[mac2jb validateRun](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-homebrew.cjs#L121-L131))

## A4. v0.8.2 vs "current pinned, driven manually": risk and the conservative route

| Dimension | v0.8.2 | v0.9.1 + CLI start + app attach |
| --- | --- | --- |
| FS UI entry | Public **Start jailbreak** button | None; `fs-host.cjs` CLI supplies it |
| FS engine pin | `civswitch-kit` `76c136e8`, 123 files | `5410c7ff` (v1.0.3), 202 files, plus the later 300-second timeout update |
| OunceCake | Cellenseres `6dfd775`, standard ns2jb/WebDAV + Mac FTP | BlafKing `OunceCake-Civ7` `a645d488`, in-console FTP 2121 |
| Mount layout | `/base/exefs`, `/base/romfs` | `/base/program/<n>/{exefs,romfs,…}` |
| Validation in mac2jb | upstream reports hardware success; mac2jb integration not console-tested | provenance: earlier builds reached 4/4, this revision not yet console-tested in mac2jb |
| Cost of using it | Downgrade; loses the kaiHEN flow and later fixes | No downgrade; app verifies staged tree and attaches normally |

Pins: [v0.8.2 fs-kit provenance](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/integrations/civswitch/fs-kit/provenance.json),
[v0.9.1 fs-kit provenance](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-kit/provenance.json),
[v0.9.1 OunceCake-Civ7 provenance](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/packaging/OunceCake-Civ7-provenance.json).

**Do not use v0.8.2 for this.** It predates the Civ7-native FTP deployment,
vendors no `OunceCake-Civ7`, and its OunceCake documentation is written around a
held ns2jb/SmileBASIC session. Downgrading also drops v0.9.1's kaiHEN flow and
the later FS-engine updates. Its one advantage — the button — is replaced by
the official `fs-host.cjs` CLI plus the official attach path.

**Most conservative executable route** (no reinstall of the trigger, no
console command from this note). **Gate first:** if `Load Game` on your
semi-untethered save goes straight into CivSwitchFS/kaiHEN, stop here — that
boot has no waiting loader and no retained ns2jb RPC, so OunceCake is not
reachable. The rest of the route applies only to a loader-only boot.

1. While kaiHEN is still alive, take a save backup with the listed Checkpoint;
   the FS exploit writes in `save:/` scratch and can wedge the console
   (civswitch-kit §10). If the console has already restarted, kaiHEN is gone
   but this route does not need it.
2. Keep the console and Mac on the same LAN; wired is the upstream
   recommendation.
3. Open mac2jb v0.9.1 and leave it open. Locate the newest
   `~/Library/Application Support/mac2jb/Sessions/<UUID>/`.
4. On the console, establish a **loader-only** session: either `Load Game`
   lands on `Awaiting payload at <console-ip>:9026`, or stop if the persistent
   chain has already run. That session is unsuitable for the loader-only route.
   Do not delete, overwrite, or reinstall the existing persistent trigger.
5. In Terminal, run the exact `fs-host.cjs` command from A3 with the console
   IPv4, the Mac IPv4, that runtime root, and `--wait-for-loader`. When it
   prints `held-ready`, copy its `runPath`; a five-minute timeout means the
   loader was not waiting.
6. In mac2jb: **RPC already held → Connect to open RPC** (paste the path), or
   **Find open RPC**. Confirm the profile is the Civilization VII filesystem
   session.
7. OunceCake row → console IPv4 → **FTP on Switch** → pick the game →
   **Open selected game** → copy `ftp://<console>:2121/`.
8. Download with a binary/passive FTP client, or use upstream `--tar` if you
   deliberately run the CLI OunceCake instead of the app UI. Keep the whole
   tree.
9. Stop in this order: stop the OunceCake homebrew in the app → disconnect the
    attached RPC → Ctrl-C `fs-host.cjs` → wait for its clean `stopped` proof →
    close Civilization VII. If cleanup is marked blocked, restart the console;
    do not relaunch another homebrew in that session.

Operational limits: only one homebrew launch is allowed per held run
(`launchAttempted`); the FTP dies when Civ VII or the run dies; with
`--wait-for-loader` the wrapper gives up after five minutes; the exploit is
probabilistic per boot; and there is still no first-party ban statement.

## A5. Handing the FTP output to mac2jb NUP pack + verify

The raw FTP root is **not** a NUP dump bundle. NUP discovers `base/`,
`updates/<decimal>/`, `dlc/<16-hex>/<index>/`, and derives the base title ID
from `exefs/main.npdm` (or `main.npdm`) at the package root.
([discover.py](https://github.com/a55uka/nup/blob/a4840f06c94ddeb414eea5b33c9704ffe995f11c/tools/nup/nup/discover.py#L126-L152),
[`_find_npdm`](https://github.com/a55uka/nup/blob/a4840f06c94ddeb414eea5b33c9704ffe995f11c/tools/nup/nup/discover.py#L72-L107))
Pointing it at `/base/program/0/...` therefore produces a wrong tree and loses
the title ID. Normalize by hand first:

| Downloaded FTP path | NUP dump path |
| --- | --- |
| `/base/program/<n>/exefs`, `/base/program/<n>/romfs` | `base/exefs`, `base/romfs` |
| `/updates/<decimal>/program/<n>/exefs\|romfs` | `updates/<decimal>/exefs\|romfs` |
| `/dlc/<16-hex>/<version>/base/program/<n>/exefs\|romfs` | `dlc/<16-hex>/<version>/exefs\|romfs` |
| `/dlc/<16-hex>/<version>/updates/<patch>/program/<n>/…` | no NUP equivalent; omit or merge manually |
| `logo`, `meta`, `control`, `manual`, `legal` | optional; NUP archives whatever is in the package root |

Rules that matter:

- Keep `exefs/main.npdm`; it supplies the base title ID. The first-level
  `dlc/<16-hex>` must be the addon title ID (OunceCake already names it that
  way); the second-level name is the DLC index/version.
- NUP models one package per base directory. A Switch 2 Edition base with
  `program/0` and `program/1` cannot be represented as one NUP base; split it
  or pack only the program you intend to preserve.
- `--tar` outputs are archives, not content directories; extract before
  packing.
- `.listing` files are excluded by NUP; remove other dump-tool artifacts.

Then in mac2jb: **NUP → Get pinned NUP source → Choose dump folder… → Choose
.nup destination… → Pack and verify NUP**. mac2jb runs `nup pack <dump>
<partial> --quiet`, then `nup verify <partial>`, and only then hard-links the
partial to the final path; it refuses to overwrite an existing `.nup`. The tool
runs locally and does not use RPC.
([gui-nup.cjs](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-nup.cjs#L176-L190),
[NUPToolsView](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/NUPToolsView.swift#L120-L150))
`verify` proves structure, TOC hash, and per-file SHA-256; it does **not** prove
bootability, installability, or console acceptance.

## Unknowns added by this appendix

- Whether the Civ7 FS exploit can be started while kaiHEN is still active, or
  whether the already-open loader can be reused after the kaiHEN start. No
  first-party statement; treat "one loader consumer at a time" as the safe rule.
- Whether the installed semi-untethered image ever leaves a loader waiting on
  9026. Its README says later Load Game starts auto-acquire FS and run kaiHEN,
  so the default answer is no; the loader-only path above assumes a separate
  chat-screen loader send.
- Whether v0.9.1's pinned `civswitch-kit` `5410c7ff` has been console-tested in
  mac2jb; its own provenance says earlier builds reached 4/4, this revision not
  yet.
- Whether v0.8.2's FS button + Cellenseres OunceCake ever produced a working
  Civ7 FTP run. No first-party evidence found.
- Multi-program base packages and DLC data patches in NUP: no first-party
  mapping from OunceCake's `/program/<n>` and `/updates` sub-views.
- Ban risk: still no first-party statement for kaiHEN, CivSwitch FS,
  OunceCake, or NUP.

## 中文摘要（CivSwitch/OunceCake 专节）

- **CivSwitch FS 与 SmileBASIC 无关**：它在 Civ VII 里跑 `--target civ7` 的
  ns2jb stage 2，走 9026 loader；不需要 SmileBASIC 程序或存档。但它需要
  **Civ VII Load Game**（现有固化触发即可，**不要重装**）、**NS2 与 Mac 两个
  IPv4**、以及 **4/4 + held RPC**。4/4 是四个流水阶段，不是四次独立证明；
  upstream 说每 boot 命中率约 30%。
- **关键限制**：你装的是 semi-untethered 的 CivSwitchFS-kaiHEN。它自己的
  README 写明以后每次 Load Game 会**自动获取 FS 并启动 kaiHEN**，而且
  **RPC 已被移除**；这不是一个停在 9026 等 payload 的 loader，也没有
  ns2jb retained endpoint，OunceCake 接不上去。只有 **loader-only** 启动
  （Load Game 停在 `Awaiting payload`，或用聊天框重新发一次 loader 但**不**
  安装触发）才适用下面的路线；否则在这台机器上 OunceCake 走不通，退路是
  Checkpoint 存档，而不是重装触发或降级。
- **v0.9.1 的 OunceCake 在该会话里只给一个入口：FTP on Switch**，地址
  `ftp://<console>:2121/`，匿名只读，二进制模式；服务器跑在主机上（Civ VII
  进程内），不是 Mac 端；WebDAV 和 "FTP on this Mac" 在该 profile 下被隐藏/
  拒绝。目录是 `/base/program/<n>/{exefs,romfs,…}`、
  `/updates/<十进制>/program/<n>/…`、`/dlc/<16位ID>/<版本>/base/program/<n>/…`。
- **v0.9.1 没有公开的 FS 启动按钮**：`CivSwitchFSModel`、会话视图和
  `fs-host.cjs` 都还在，但 Swift 里没有 `civFS.start(...)` 调用，视图只在
  `isRunning/failed` 时可达。官方 CLI 是：
  `"$R/node" "$R/integrations/civswitch/fs-host.cjs" <NS2_IP> <MAC_IP> "$R" --wait-for-loader`。
  拿到 `held-ready` 的 `runPath` 后，用 app 的 **RPC already held → Connect
  to open RPC** 接回去，就能用官方 OunceCake 按钮和 SaveKit。
- **不要退回 v0.8.2**：它的 FS 按钮虽在，但 FS 引擎更旧，且不带
  OunceCake-Civ7，只有 Cellenseres 的标准 ns2jb 版（README 还要求开
  SmileBASIC）。在**能拿到 loader-only 会话**的前提下，v0.9.1 + CLI 启动 +
  app attach 是维护性最好的保守路线；代价是 mac2jb 自己也标注该 upstream
  修订尚未在 mac2jb 实测。拿不到 loader-only 就不要硬上，也不要降级。
- **NUP 不能直接吃原始 FTP 树**：先按上表把 `program/<n>` 拍平到
  `base|updates/<ver>|dlc/<id>/<ver>` 的 `exefs/romfs`，保留
  `exefs/main.npdm`，再在 mac2jb NUP 里 **Pack and verify NUP**；verify 只
  证明容器完整性，不证明可启动或可安装。

---

# 2026-11-22 addendum: eShop, firmware updates, and uninstalled digital games

**Dated 2026-11-22.** Scope: the same console (Switch 2, system **23.0.1**,
`kaiHEN` alive, **90DNS** configured), one digital title already purchased but
never downloaded. Question: can it be downloaded and then dumped to NUP without
updating firmware?

No console or network setting was changed for this note. Sources are Nintendo
support, the 90DNS project, `ouncebrew/hblist`, and the dumpers' own source.
This section does **not** recommend bypassing a firmware requirement, disabling
a security mechanism, or using a third-party store.

## Short answer

| Question | Answer | Basis |
| --- | --- | --- |
| Does 90DNS block Nintendo eShop? | **Yes.** 90DNS explicitly says eShop, updates, telemetry, social features and online play do not work. | 90DNS README, Documented |
| Does merely connecting to Nintendo services auto-update firmware? | **Auto-download yes; install is a separate prompt** in Nintendo's Switch 2 wording. There is a documented *software* auto-update toggle, but no documented system-firmware auto-download toggle. | Nintendo support, Documented |
| Is 23.0.1 still able to use eShop? | 23.0.1 is **not** the latest (23.5.0 is), and Nintendo says to update to the latest before use. With 90DNS, eShop is blocked outright. Exact non-blocked 23.0.1 behavior is not officially documented. | Nintendo + 90DNS, Inference |
| First-party way to download a purchase without updating firmware? | **No documented method.** Every official path needs the console online to Nintendo services; there is no PC/offline package import. | Nintendo support, Documented |
| Can KaiDump/OunceCake download or export a title that was never installed? | **No.** Both enumerate installed NCM content (or an inserted card) and mount that content. Neither has a download path. | Code, Documented |

## 1. 90DNS and the eShop

The 90DNS README is unambiguous: it is a "Nintendo Switch DNS setup … for
blocking (hopefully) all Nintendo servers", and "[a]s it blocks Nintendo
servers, eshop, updates, telemetry, social feature and online play will not
work." ([90DNS README](https://gitlab.com/a/90dns/-/blob/master/README.md))

Its own test guidance matches that: on Switch 1, opening eShop and getting
`2811-1007` means 90DNS is working; successfully reaching eShop means it is
not. On Switch 2 it uses a connection test (`2160-8007` is the expected
blocked result) and tells users to disable IPv6. ([90DNS README](https://gitlab.com/a/90dns/-/blob/master/README.md))

**Fact:** eShop cannot be used while 90DNS is in effect. Any eShop session
requires reaching Nintendo's servers — the same reachability that lets the
console check for and download system updates. There is no documented
"eShop-only" mode in 90DNS.

This is also the supported homebrew baseline: hblist's prerequisites are
firmware **23.0.1** plus "90DNS or other blocking methods". ([hblist](https://ouncebrew.github.io/hblist/),
[pinned index](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md))
The list is written for a console that is *not* talking to Nintendo.

## 2. Auto-download vs. install, and the auto-update toggle

Nintendo's Switch 2 update page says: "When your Nintendo Switch 2 is
connected to the Internet, the system update data will be downloaded
automatically. After the download is completed, you will be prompted to update
the console before starting the software, so please follow the on-screen
instructions to update it." ([Nintendo MY update page](https://support.nintendo.com/my/switch2/update/index.html))
The US article uses the same "in most situations … automatically download"
wording. ([Nintendo US, a_id 68473](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68473))
The Switch 1 article repeats it for that console. ([Nintendo US, a_id 22525](https://en-americas-support.nintendo.com/app/answers/detail/a_id/22525))

So the distinction is:

- **Download:** automatic while online; no user confirmation described.
- **Install:** Nintendo's Switch 2 wording describes a prompt before starting
  software. That is not a silent install in the documented flow.
- **"Software Auto-Updates":** a separate `System Settings → System` toggle
  that automatically downloads updates *for installed games/apps*. It does not
  describe console firmware. ([Nintendo US, a_id 68335](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68335))
- **System firmware:** Nintendo's settings overview lists the software toggle,
  but no equivalent toggle for system-update download/install. ([Nintendo US, a_id 68229](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68229))
  Turning "Software Auto-Updates" off therefore does not disable the
  system-update download described above; the two are documented separately.

**Fact:** connecting to Nintendo services can leave a downloaded system update
pending, and the documented path asks the user to install it.

**Unknown:** the official pages do not state whether a restart or sleep mode
can install a pending system update without an on-screen confirmation. A
90DNS note about a pending update being present, and its documented
recovery-mode removal, shows that a downloaded update can sit pending; the
same note says to power off rather than reboot when a pending update is
suspected, which implies a normal reboot is treated as an install opportunity.
That is 90DNS project guidance, not a Nintendo statement, and this note does
**not** recommend the removal procedure. Treat "download happened" as "the
update is now waiting for an install opportunity", not as harmless.

**Most conservative reading:** do not connect this console to Nintendo
services expecting to remain on 23.0.1. The auto-download itself is automatic;
only the final install step is described as prompted.

## 3. eShop and firmware 23.0.1

Nintendo's current version is **23.5.0**, released 2026-11-09/10 depending on
the regional page; 23.0.1 was released 2026-10-01. ([Nintendo MY update page](https://support.nintendo.com/my/switch2/update/index.html),
[Nintendo US, a_id 68473](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68473))
Nintendo's instruction is: "If your system version is not up to date, please
update it to the latest version." ([Nintendo MY update page](https://support.nintendo.com/my/switch2/update/index.html))
eShop itself requires an Internet connection and a Nintendo Account. ([Nintendo AU download guide](https://www.nintendo.com/au/nintendo-eshop/how-to-download-nintendo-switch-2-games-from-nintendo-eshop/))

The 90DNS project's technical note explains the WebKit gate that affects
eShop: eShop works in the `unknown` state, or in `no_update_needed` within the
last 24 hours; in `update_needed` or `network_error`, "all
non-captive-portal-webkits (e.g. eshop) do not work". ([90DNS README, "Ultranag"](https://gitlab.com/a/90dns/-/blob/master/README.md))
On 23.0.1 with 23.5.0 published, a successful update check would report
`update_needed`; with 90DNS the check reports `network_error`. Either state
blocks eShop.

No Nintendo page was found that states "eShop requires the latest system
version" verbatim. The requirement is inferred from Nintendo's "update to the
latest" instruction plus the update-check gate above, not from a per-version
eShop compatibility table.

**Fact:** 23.0.1 is not the latest; 90DNS blocks eShop; Nintendo tells users to
update before use.

**Inference:** a non-blocked 23.0.1 console is expected to be pushed toward
23.5.0 before eShop is usable. Whether Nintendo still serves eShop on 23.0.1
without a prompt is not documented, and this note does not test it.

**Most conservative choice:** treat this console as having **no eShop access**
while it stays on 23.0.1 + 90DNS.

## 4. First-party download without a firmware update

Nintendo documents three relevant paths, all of which need the console online:

1. Purchase in the console eShop → the download begins automatically after
   "Thank you". ([Nintendo eShop purchase page](https://support.nintendo.com/my/switch2/play/digital/eshop/buy/index.html))
2. On Switch 2, re-download through **Virtual Game Cards**, not eShop: "In the
   'Virtual Game Card' section of the HOME Menu, load the virtual game card of
   the purchased software to start downloading. You cannot re-download it from
   the Nintendo eShop." ([same page](https://support.nintendo.com/my/switch2/play/digital/eshop/buy/index.html))
3. Loading a virtual game card requires an internet connection; "The software
   will begin downloading if necessary when you load the virtual game card."
   The same page also offers loading from the Nintendo Account website on a
   phone/PC, but the **console** must still be online. ([VGC loading](https://support.nintendo.com/my/switch2/play/digital/vgc/set/index.html),
   [VGC overview](https://support.nintendo.com/my/switch2/play/digital/vgc/about/index.html))

There is no documented offline package, PC download of game content, or local
import path. A purchase is an entitlement on the Nintendo Account, not a file
you can fetch elsewhere and install.

**Fact:** no first-party method was found to download this purchase on a
23.0.1 console that is blocking Nintendo servers.

**Unknown:** whether allowing only the specific VGC/CDN endpoints while still
blocking update endpoints would let the download complete without an update
prompt. Nintendo does not document such a split, and it is the sort of bypass
this note excludes.

**Most conservative choice:** the only sanctioned way to get the game is to
update to the current firmware and use eShop/VGC. That ends the documented
23.0.1 kaiHEN baseline (hblist's prerequisite), so it is a real trade-off, not
a workaround. If staying on 23.0.1 matters more, accept that the purchase
cannot be downloaded on this console under these rules.

## 5. KaiDump and OunceCake cannot fetch an uninstalled title

Both tools operate on content that already exists and can be mounted; neither
contains a Nintendo download client.

- **KaiDump:** `discover_accessible_applications()` opens the NCM content-meta
  databases for internal user storage, SD card, and game card, and lists
  `NcmContentMetaType_Application` entries with `NcmContentInstallType_Full`.
  Export then resolves installed content and mounts its RomFS/ExeFS. There is
  no HTTP/CDN download code. ([catalog.c](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/source/catalog.c#L278-L347),
  [content_access.c](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/source/content_access.c#L971-L1042))
- **OunceCake:** `discoverInstalled()` opens NCM content-meta databases for
  storages 4/5/2 and lists installed base/update/DLC content; mounting is done
  through an existing `ns2jb` RPC session. The README is explicit: the files
  "are loaded normally by the system, then pulled over FTP". ([content.cjs](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/content.cjs#L19-L156),
  [README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md))

Consequences:

- A purchased-but-never-installed title has no NCM application/content record
  and is not on a card, so KaiDump cannot list or resolve it.
- OunceCake's picker is an *installed-content* picker; an absent title is not
  in the list.
- hblist lists neither tool and contains no content dumper; KaiDump is outside
  the list, and OunceCake is an `ns2jb`/PC route, not kaiHEN. ([hblist](https://ouncebrew.github.io/hblist/))

**Fact:** for an uninstalled purchase, the answer is no for both tools.

**Unknown:** whether KaiDump 1.0.5 still works on kaiHEN 20261117.1 at 23.0.1
(already an open unknown in this note). This does not change the download
answer: a dumper cannot dump what the console never received.

## Bottom line for this console

With **23.0.1 + kaiHEN + 90DNS** unchanged:

- eShop: not usable (90DNS); even without 90DNS, 23.0.1 is outdated and
  Nintendo says to update.
- Downloading the purchased title: no first-party path without reaching
  Nintendo services, and reaching them exposes the console to the automatic
  system-update download.
- Dumping it: impossible until the title is installed; KaiDump/OunceCake only
  read content that is already present.
- Already-installed games/cards remain dumpable exactly as the earlier
  sections describe.

The two goals — keep the 23.0.1 kaiHEN/90DNS setup, and download a
never-installed eShop purchase — are mutually exclusive under first-party
rules. That is not a missing tool; it is the documented design of both sides.
Do not solve it by selectively unblocking eShop while blocking update
domains, by using a third-party store, or by disabling a security mechanism;
none of those is a first-party-supported path, and none is recommended here.

## Unknowns added by this addendum

- Exact eShop behavior on an unblocked 23.0.1 console; Nintendo publishes no
  per-version eShop compatibility statement.
- Whether a pending system update can install on restart/sleep without an
  explicit confirmation; Nintendo's pages describe a prompt before starting
  software but do not cover every restart path.
- Whether a narrowly scoped VGC/CDN allowlist could download without an update
  prompt; undocumented, and deliberately not tested here.
- Ban/account risk of mixing kaiHEN with any Nintendo-service access; 90DNS
  itself says it is "not guaranteed to prevent bans".

## 中文摘要（eShop/固件/未安装游戏）

- **90DNS 会直接封死 eShop**：其官方 README 明说 eShop、更新、遥测、社交和
  在线游戏都不可用；Switch 1 的验证码是 `2811-1007`，Switch 2 用连接测试
  `2160-8007`。hblist 的前置条件也正是 **23.0.1 + 90DNS/其他阻断**，这套
  组合本来就不与 eShop 共存。
- **自动下载 ≠ 自动安装**：官方说联网时系统更新数据会自动下载；Switch 2
  页面说下载完成后、启动软件前会提示更新。`Software Auto-Updates` 只管已装
  游戏/应用，不是主机固件；官方设置列表里没有固件自动下载开关。重启/睡眠
  是否会在无提示下安装，官方没写，按"已下载=随时可能被要求安装"处理。
- **23.0.1 不是最新**：最新是 **23.5.0**（2026-11-09/10），23.0.1 是
  2026-10-01。任天堂要求"不是最新就更新到最新"；90DNS 的技术说明还指出
  eShop 的 WebKit 只在 `unknown`/`no_update_needed` 下工作，
  `update_needed`/`network_error` 都会挡掉。所以 23.0.1 + 90DNS 下没有
  eShop；解除阻断后的具体行为没有官方逐版本说明，不要拿它做实验。
- **没有第一方"免更新下载"路径**：eShop 购买后自动下载；Switch 2 的再次
  下载走 **Virtual Game Cards**（官方明说不能从 eShop 重新下载），加载 VGC
  需要主机联网并会自动下载。官方没有 PC 下载游戏内容或本地导入的途径。
- **KaiDump/OunceCake 都下载不了未安装的游戏**：KaiDump 枚举 NCM 的
  internal/SD/game-card 内容库（Full install）；OunceCake 的
  `discoverInstalled()` 也是列已安装的 base/update/DLC，再通过 ns2jb 挂载。
  两者都只读"已经在机器/卡带上"的内容，没有 Nintendo 下载客户端。
- **保守结论**：保持 23.0.1 + kaiHEN + 90DNS，就接受这台机器不能下载这个
  已购未装游戏，也不能 dump 它；已安装游戏/卡带不受影响。要下载就只能按
  第一方路径升级到最新并用 eShop/VGC，代价是离开 hblist 的 23.0.1 基线。
  不要用"只放行 eShop、继续挡更新"、第三方商店或关闭安全机制来绕；这些
  都不是第一方支持的方式。

## Sources added by this addendum

| Source | Pin / page |
| --- | --- |
| 90DNS | [README @ master](https://gitlab.com/a/90dns/-/blob/master/README.md) |
| Nintendo Switch 2 system update | [US a_id 68473](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68473); [MY update page](https://support.nintendo.com/my/switch2/update/index.html) |
| Nintendo Switch system update | [US a_id 22525](https://en-americas-support.nintendo.com/app/answers/detail/a_id/22525) |
| Software Auto-Updates | [US a_id 68335](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68335) |
| System settings overview | [US a_id 68229](https://en-americas-support.nintendo.com/app/answers/detail/a_id/68229) |
| eShop purchase / Switch 2 re-download | [Nintendo MY eShop buy page](https://support.nintendo.com/my/switch2/play/digital/eshop/buy/index.html) |
| Virtual Game Cards | [loading](https://support.nintendo.com/my/switch2/play/digital/vgc/set/index.html); [overview](https://support.nintendo.com/my/switch2/play/digital/vgc/about/index.html) |
| eShop download guide | [Nintendo AU](https://www.nintendo.com/au/nintendo-eshop/how-to-download-nintendo-switch-2-games-from-nintendo-eshop/) |
| hblist | [site](https://ouncebrew.github.io/hblist/); [index @ `5167832`](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md) |
| KaiDump | [`11c0f95c` catalog.c](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/source/catalog.c); [content_access.c](https://github.com/BlafKing/KaiDump/blob/11c0f95cbec5d6fd5cac8b04e02486fd4c7f215b/source/content_access.c) |
| OunceCake | [`ef81b7f3` content.cjs](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/engine/content.cjs); [README](https://github.com/misshexa66/OunceCake/blob/ef81b7f3ef4bb8db6d429b6dddd7a476e6b0ce02/README.md) |

---

## Addendum (2026-11-22): can Checkpoint's cloud scripts carry a 102 GB NUP?

**Pin:** `wowilookgood/Checkpoint` @
[`9872496`](https://github.com/wowilookgood/Checkpoint/tree/9872496367323816b336ed3f2927ab09dcba07cf)
(v5.3.0-switch2-1), plus hblist @ `5167832`. Verdict up front: **no** — it
uploads Checkpoint save backups, and hblist has no second direct-to-cloud tool.

### 1. Hardware validation status on the NS2 fork

- Fork README, verbatim: "Not checked yet: restore, docked mode, **scripts**,
  wireless transfer, and the FTP, MTP and HTTP log servers." Validated so far:
  UI draws, saves listed, one title's backup byte-identical to a reference.
  ([README #L11-L13](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L11-L13))
- Google Drive and WebDAV are **bundled scripts**, so both are in that unchecked
  set. The fork's issue tracker (2 issues as of 2026-11-22) contains no script
  report either way.
- Consequence: "shipped in the NRO" ≠ "runs under kaiHEN 20261113". Nothing in
  the repository claims otherwise.

### 2. What it will upload: backups only, not arbitrary SD files

- The UI exposes exactly what `scripts/googledrive.md` and `webdav.md` describe:
  **All titles**, **This title**, **One backup…** — every source is a folder under
  `sdmc:/switch/Checkpoint/saves/<title>/<backup>/`. There is no file picker and
  no NUP path.
- The scripting API does have `web_upload_file(method, url, headers, filePath,
  out, outSize, respHeaders)`, which streams **any** SD file by path
  ([scripts/README.md §7.6](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/README.md#L565-L605)).
  So a hand-written `.c` script could raw-PUT a NUP; nothing bundled does, and
  no script hashes or verifies what it sent. `browser.c` handles SD files but
  only zips/unzips locally — it never calls an upload binding.

### 3. OAuth, ZIP, upload mechanics, memory and size limits

| Facet | What the pinned code/doc actually does | Source |
| --- | --- | --- |
| OAuth | Google **device flow**; you must create your own Cloud project and an OAuth client of type "TVs and Limited Input devices"; `config/client_secret.json` is read once, sealed into `config/gdrive.vault`, then deleted. Scope is `drive.file` (only files the script created). Left in *Testing*, Google may expire the refresh token after ~7 days for some configurations. | [googledrive.md](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/googledrive.md) |
| ZIP | Store-only, **no Zip64**: `kZipMaxSize = 0xFFFFFFFF` caps both a single entry and the whole archive; `zip_dir` returns `-1` on overflow. The temp archive is `<app root>/config/_gdrive_tmp.zip` (and `_webdav_tmp.zip`), i.e. the SD card needs free space for a second full copy. | [`transferprotocol.hpp` #L71-L83](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/transferprotocol.hpp#L71-L83), [`zip_api.cpp` #L178-L212](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/zip_api.cpp#L178-L212) |
| Drive upload | Opens a session with `uploadType=resumable` (POST/PATCH), takes `Location`, then sends the **entire file in one PUT**. No `Content-Range`, no chunk loop, no resume: a dropped transfer or hold-B means the next run starts over. An existing Drive file of the same name is replaced in place instead of duplicated. | [`googledrive.c` #L1069-L1160](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/common/universal/googledrive.c#L1069-L1160) |
| WebDAV upload | Single `PUT` of the streamed file, redirects deliberately not followed; bulk runs `PROPFIND` and skip names already on the server, "One backup…" forces a replace. Downloads (restore) pass through memory, so an oversized restore can fail; uploads stream. | [`webdav.c` #L1034-L1060](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/common/universal/webdav.c#L1034-L1060), [webdav.md](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/webdav.md) |
| Memory | File bytes never enter picoc's heap (64 KB); the upload uses libcurl `CURLOPT_UPLOAD` + `CURLOPT_INFILESIZE_LARGE` from the file handle. Response bodies do go to the script heap, hence `-2` for huge responses. | [httpcall.cpp #L150-L200](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/httpcall.cpp#L150-L200), [scripts/README.md §Memory/§Limits](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/README.md#L206-L272) |
| TLS / network | `CURLOPT_SSL_VERIFYPEER = 0` — certificates are **not** verified; low-speed abort at 300 B/s for 10 s. | [httpcall.cpp #L136-L145](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/httpcall.cpp#L136-L145) |
| Vault key | `device_seal` uses AES-256-GCM; the Switch half is the **SPL** device key, with serial-number fallback, or passphrase-only if no device source answers. | [`seal_api.cpp`](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/seal_api.cpp), [`switch/.../scripthost.cpp` #L285-L302](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/switch/source/script/scripthost.cpp#L285-L302) |

"Resumable" in the code means the Drive *session* is resumable in principle, not
that this client resumes: it never queries the session offset or sends a
`Content-Range`, so there is nothing to continue from.

### 4. Other direct cloud-upload tools in hblist

None. At `5167832` the 28-entry list has Checkpoint as the only tool with cloud
sync; OunceShell and FTPD Plugin are transport only, and there is no
curl/rclone/Nextcloud client NRO.
([index.md @ `5167832`](https://github.com/ouncebrew/hblist/blob/5167832666f16ff0d4b36923b90efcecb720ab2a/docs/index.md))

### 5. Recommendation for a ~102 GB game dump

Do **not** use Checkpoint for this, with either script:

1. The bundled paths accept only Checkpoint backup folders; the ZIP stage
   refuses anything over 4 GiB (`0xFFFFFFFF`, no Zip64), so a 102 GB NUP cannot
   even enter the Drive/WebDAV upload path.
2. Scripts are explicitly unvalidated on this console, and Checkpoint's own
   FTP/MTP/HTTP servers are in the same unchecked list.
3. A bypass would mean a custom `web_upload_file` raw PUT: no chunking, no
   resume, no post-upload hash, TLS verification disabled, and no evidence in
   the repo that a multi-GB single PUT was ever exercised on NS2.
4. Practical: a NUP that size needs exFAT (FAT32's 4 GiB per-file cap), and the
   ZIP route would additionally need roughly its own size in free SD space.

Keep the existing route: OunceShell (port 1337) or the FTPD plugin (port 5000)
→ Mac over the LAN → `rclone` to Google Drive. rclone's Drive backend switches
to **chunked** uploads above the 8 MiB `--drive-upload-cutoff` and uses an 8 MiB
`--drive-chunk-size` by default, which is what gives retry/offset semantics at
this size ([rclone drive docs](https://rclone.org/drive/#drive-upload-cutoff)).
Verify with Drive's md5 via `rclone check`; the rclone FTP backend itself has no
checksums ([rclone FTP limitations](https://rclone.org/ftp/#limitations)).
If WebDAV is preferred on the receiving side, `rclone serve webdav` is a
documented target of the Checkpoint script — still bounded by point 1 above.

### Unknowns added by this addendum

- Whether the Scripts menu and interpreter run at all under kaiHEN release
  20261113 at firmware 23.0.1. The fork's own README lists scripts as
  unchecked, and no issue reports either outcome.
- Whether the SPL device key answers on Switch 2 under kaiHEN. If it does not,
  `device_seal` falls back to the serial number, and with no device source at
  all a passphrase-only vault is still written — but none of these paths is
  validated on this console.
- Whether libcurl on the NS2 build can complete a multi-GB single `PUT`; the
  scripted paths never reach that size because of the 4 GiB ZIP ceiling, so
  there is no precedent to cite.
- Google's behaviour for a very large single-request body on a resumable
  session URI is not documented in the repository, and the client sends no
  chunk headers.
- The cloud scripts perform no content hash after upload; a "success" is only
  the HTTP 200/201 (Drive) or 200/201/204 (WebDAV) status.

## Addendum (2026-11-22): kaiHEN NRO Google Drive uploader — platform, dependencies, and test seams

Scope: research/design only; no product code changed. This section answers the
build questions that the Checkpoint assessment above leaves open: which program
type to ship, what the official devkit actually gives you, what a correct Drive
resumable upload must do at 40+ GiB, and where to put the host-testable seams.

### 1. Verdict: ship an NRO, not a boot plugin

| | NRO (hbmenu application) | kaiHEN plugin (`.nso` in `/kaihen/plugins`) |
| --- | --- | --- |
| Lifecycle | Launched from hbmenu; foreground applet; exits back to hbmenu; no boot-time autostart. kaiHEN starts hbmenu after a game is opened with R held ([README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md#L19-L29)). | Bootstrap starts each plugin as its own process at boot; it receives an SM session and an FS-root clone, then runs headless; HEN lists only plugins that publish an IPC service and report ready within 5 s ([PLUGINS.md](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/libkaihen/PLUGINS.md#L3-L30)). |
| UI | Proven: Checkpoint's NS2 NRO draws with OpenGL ES 3 and lists saves on-console ([README](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L3-L13)); OunceShell is a file-manager NRO ([README](https://github.com/kurumuz/ounceshell/blob/b2655caf6f8e48084bde84f18c28f834358f8286/README.md#L1-L10)). | None by construction: the documented plugin template sets `AppletType_None` and a 2 MiB heap ([plugin.h](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/libkaihen/include/kaihen/plugin.h#L26-L31)). No gfx/swkbd path is documented for plugins. |
| Network | FS and BSD sockets are libnx-compatible; OunceShell ships an FTP server in an NRO. libcurl is available and Checkpoint links it, but the fork explicitly lists scripts and wireless transfer as unchecked on NS2 ([README](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L13), [Makefile](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/switch/Makefile#L114)). | BSD sockets are proven by FTPD, which accepts, binds, listens and serves files on port 5000 ([main.c](https://github.com/NerdsMcGee/kaihen-ftpd-plugin/blob/e91bdec0d7d17ca217012c63d12b3c7a358a0f99/source/main.c#L700-L727)). TLS/curl in a plugin has no shipped example; treat it as unknown. |
| Best fit | Interactive OAuth device flow, code display, file picker, progress, retry/cancel. | A future background upload queue, started at boot, controlled from an NRO over HEN's plugin IPC. Extra scope; not the minimum product. |

Conclusion: an NRO is the correct minimum. A plugin would need a second
front-end, cannot show the device code or a progress UI, and its 2 MiB default
heap is a poor fit for 16 MiB chunk buffers. The plugin split is only worth
revisiting after the NRO uploader works end to end.

### 2. What the official devkit provides

- **libounce** is "libnx with changes and additions made for Switch 2"; including
  `$(DEVKITPRO)/libounce/switch2_rules` and linking `-lnx` is the libnx API
  surface ([libounce README](https://github.com/ouncebrew/libounce/blob/32e7ac414ee1cd98922f66a059be5a85e99feea5/README.md#L1-L15)).
- **libkaihen** is only needed for kaiHEN-specific APIs. `JIT.md` describes the
  JIT provider; an uploader generates no code, so it does not need `-lkaihen`
  ([JIT.md](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/libkaihen/JIT.md#L3-L9)). Checkpoint's NS2 link line
  confirms the practical set: `-lcurl -lmbedtls -lmbedx509 -lmbedcrypto -lz -lnx`,
  with no libkaihen ([Makefile](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/switch/Makefile#L114)).
- **OunceVK is not required.** The devkit supplies Vulkan/EGL/GLES, but Checkpoint
  draws its NS2 UI with EGL/GLES because deko3d is absent from the devkit
  ([README](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L5), [Makefile](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/switch/Makefile#L12-L18)).
  A simple UI can use EGL/GLES directly, or SDL2, which the devkit says works
  unchanged ([devkit README](https://github.com/ouncebrew/ounce-devkit/blob/5e957599bd498643d82e5470aec80da67a12685d/README.md#L46-L54)).
- **Portlibs come from devkitPro unchanged** ([devkit README](https://github.com/ouncebrew/ounce-devkit/blob/5e957599bd498643d82e5470aec80da67a12685d/README.md#L5-L13)).
  The relevant packages at the pinned devkitPro tree are:
  `switch-curl 7.69.1` built with the **libnx TLS backend**, `--without-ssl`,
  `--disable-ipv6`, `--disable-threaded-resolver`
  ([PKGBUILD](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/curl/PKGBUILD#L1-L40));
  `switch-mbedtls 2.28.10` ([PKGBUILD](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/mbedtls/PKGBUILD#L1-L15));
  `switch-jansson 2.11` for JSON ([PKGBUILD](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/jansson/PKGBUILD#L1-L15));
  and zlib. So no new HTTP/TLS/JSON dependency has to be invented.
- **File I/O:** stdio over `sdmc:` is available. Stream from the file with
  `CURLOPT_UPLOAD` + `CURLOPT_READDATA`/`CURLOPT_READFUNCTION` +
  `CURLOPT_INFILESIZE_LARGE` rather than loading it. Checkpoint demonstrates that shape
  ([httpcall.cpp](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/httpcall.cpp#L188-L193)),
  but use `fseeko`/`ftello` and `off_t`/`uint64_t`; its `file_size()` truncates
  through `int ftell`
  ([googledrive.c](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/scripts/common/universal/googledrive.c#L1143-L1154)).
  A 40 GiB file must never pass through a 32-bit size variable.
- **TLS/CA is possible but must be wired explicitly.** The libnx backend imports a
  PEM named by `CURLOPT_CAINFO` into the `ssl` service and sets
  `SslVerifyOption_PeerCa | HostName` when `verifypeer`/`verifyhost` are on
  ([switch-curl.patch](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/curl/switch-curl.patch#L663-L683),
  [verify options](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/curl/switch-curl.patch#L774-L778)).
  The package installs no CA file, and the backend sets
  `SslOptionType_SkipDefaultVerify`
  ([patch](https://github.com/devkitPro/pacman-packages/blob/5c46517a8a1a1f0939a90b8068655ea00fa125b9/switch/curl/switch-curl.patch#L765-L768)),
  so with verification on, the imported PEM is the trust source. The NRO
  should ship a Mozilla/GTS-root PEM, call
  `CURLOPT_SSL_VERIFYPEER=1`, `CURLOPT_SSL_VERIFYHOST=2`, and `CURLOPT_CAINFO`
  pointing at it. Checkpoint's `VERIFYPEER=0` is not a pattern to copy
  ([httpcall.cpp](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/httpcall.cpp#L138-L143)).
- **Encrypted credentials are buildable but not free.** mbedTLS provides
  AES-256-GCM and PBKDF2; Checkpoint's vault format (versioned header, salt,
  nonce, GCM tag, PBKDF2, optional console key) is a sound design
  ([seal_api.cpp](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/seal_api.cpp#L60-L85)).
  Its NS2 key source is SPL `splCryptoGenerateAesKek` with a serial-number
  fallback ([scripthost.cpp](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/switch/source/script/scripthost.cpp#L285-L302));
  whether SPL answers on Switch 2 under kaiHEN is unverified. Libnx exposes
  `csrngGetRandomBytes` and `randomGet` for salt/nonce
  ([csrng.h](https://github.com/switchbrew/libnx/blob/b156b4774fb2df7b93402169509266da7547fc4c/nx/include/switch/services/csrng.h#L1-L20)).
  A passphrase-only vault is the safe minimum; console binding is an optional
  upgrade after the key source is proven.
- **Licensing:** libounce/libnx and libkaihen are ISC; kaiHEN is GPL-2.0
  ([README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md#L77-L84)).
  Checkpoint is GPLv3 with additional terms
  ([httpcall.cpp header](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/common/script/httpcall.cpp#L1-L30)).
  Its code can be studied, but copying it into an MIT-licensed NRO is not
  compatible. Reimplement the small protocol pieces, or adopt GPLv3 deliberately.

### 3. Drive protocol: the parts Checkpoint gets wrong for 40+ GiB

Checkpoint does get the scope right: `drive.file`, which is a **non-sensitive**
Drive scope and is allowed in the device flow
([scope table](https://developers.google.com/workspace/drive/api/guides/api-specific-auth#non-sensitive-scopes),
[allowed scopes](https://developers.google.com/identity/protocols/oauth2/limited-input-device#allowed-scopes)).
Keep it; do not request `drive` or `drive.readonly`.

The upload mechanics need to differ:

| Concern | Correct behavior | First-party source |
| --- | --- | --- |
| OAuth device flow | Create an OAuth client of type **TVs and Limited Input devices**. POST to `/device/code`, display `verification_url` + `user_code`, poll `/token` at `interval`; handle `authorization_pending` (428), `slow_down` (403), `access_denied`, expiry. Device-flow apps are assumed unable to keep secrets, yet the token request still carries `client_secret`; a shipped secret is not a security boundary. | [device flow](https://developers.google.com/identity/protocols/oauth2/limited-input-device) |
| Token lifetime | Testing-status external apps get a **7-day refresh token** unless only name/email/profile scopes are used; publish the OAuth app for a real product. Store the refresh token, refresh the short-lived access token before expiry. | [OAuth refresh-token expiry](https://developers.google.com/identity/protocols/oauth2#expiration) |
| Session creation | `POST https://www.googleapis.com/upload/drive/v3/files?uploadType=resumable` with JSON metadata (`name`, `parents`), `Authorization: Bearer`, `Content-Type: application/json; charset=UTF-8`, optional `X-Upload-Content-Type` / `X-Upload-Content-Length`. Success is **200 + `Location`**, empty body. Save the session URI; it expires after **one week**. | [resumable upload](https://developers.google.com/workspace/drive/api/guides/manage-uploads#resumable) |
| Chunking | `PUT` the session URI. Chunks must be multiples of **256 KiB** except the final chunk. `Content-Range: bytes start-end/total` uses **inclusive** end. `Content-Length` is the chunk length. 308 means received; read `Range: bytes=0-N` and continue at N+1. Never assume the server kept every byte sent. | [chunk rules](https://developers.google.com/workspace/drive/api/guides/manage-uploads#multiple-requests) |
| Resume | Query with an empty `PUT` and `Content-Range: bytes */total`. 308 + `Range` -> resume; 200/201 -> complete; **404 -> session expired, restart**; 401 -> refresh once; 403 rate-limit -> back off and retry; other 4xx -> restart; 5xx -> resume. | [resume](https://developers.google.com/workspace/drive/api/guides/manage-uploads#resume-upload), [upload errors](https://developers.google.com/workspace/drive/api/guides/manage-uploads#handle-errors) |
| Integrity | Drive's `md5Checksum` and `sha256Checksum` are **output-only** fields for binary files. Upload cannot set them as a precondition. On completion, request `fields=id,size,md5Checksum,sha256Checksum` and compare with a locally computed hash and the local size. | [File resource](https://developers.google.com/workspace/drive/api/reference/rest/v3/files) |
| Limits | Maximum file size is **5 TB**; a user may upload **750 GB/day**. A 40+ GiB NUP is well inside both, but repeated test uploads still consume the daily user quota. | [Drive limits](https://developers.google.com/workspace/drive/api/guides/limits#additional-constraints) |
| Do not | Zip the NUP (ZIP64/4 GiB/store-only problems), send it as one PUT, disable TLS verification, or report success without a hash/size check. | prior section in this document |

Practical defaults: 16 MiB chunks (a multiple of 256 KiB; 40 GiB = 2,560
chunks), a 1 MiB response-body cap, no overall transfer timeout, connect timeout
plus a low-speed abort, and per-chunk progress. The Docs do not state a maximum
chunk size; only the 256 KiB multiple is documented, so treat any "8 MiB max"
or "64 MiB max" claim as unverified.

### 4. hblist: a manual Markdown list, not a quality gate

- The list is one Markdown table in `docs/index.md`; a submission is a PR that
  adds its row(s) with source link, download type, category, author and
  Application/Plugin type ([index.md](https://github.com/ouncebrew/hblist/blob/ce1303fcc124b49058d502876d1fecf6ff8c9aa4/docs/index.md#L8-L22),
  [PR #2](https://github.com/ouncebrew/hblist/pull/2),
  [PR #14](https://github.com/ouncebrew/hblist/pull/14)).
- The repo at `ce1303f` has no `CONTRIBUTING`, no PR template, and its only
  workflow builds/deploys Pages **on push to main**, not on pull requests
  ([deploy.yml](https://github.com/ouncebrew/hblist/blob/ce1303fcc124b49058d502876d1fecf6ff8c9aa4/.github/workflows/deploy.yml#L1-L45)).
  There is no automated build, hash, size, license or "runs on hardware" check.
- Therefore inclusion is **maintainer discretion, not a guarantee** (inference
  from the absent policy/CI, not a published rule). The strongest practical
  evidence to attach: a public source repo, a release `.nro`, a README stating
  the tested firmware/kaiHEN versions, install/usage steps, known limits
  (exFAT, Google project setup), and the license. The table has no column for
  checksums or signatures, so a release artifact and reproducible build notes
  are the only quality signals a reader gets.
- A listing does not validate the uploader's Drive behavior. Keep the protocol
  tests and a console test log in the repo regardless.

### 5. Minimum module split and host-testable seams

Keep all protocol logic out of the libnx UI. The NRO is a thin shell; the core
compiles on the host with a fake HTTP transport, exactly as kaiHEN host-tests
HEN/RO with the host compiler ([README](https://github.com/ouncebrew/kaihen/blob/9aa371668e95e29c185bf6d31293aa13a0503a60/README.md#L73-L75)).

| Module | Responsibility | Host seam |
| --- | --- | --- |
| `core/http` | Request/response values; bounded body; header capture; streaming request body with offset/length; status/retry classification. | `HttpClient` interface; scripted fake. |
| `core/oauth_device` | Device-code request, poll schedule, token refresh, error mapping, expiry. | `HttpClient` + `Clock`; fake responses. |
| `core/drive_upload` | Session creation, chunk ledger, `Content-Range`/`Range`, 308/404/5xx/401 policy, completion metadata. | `HttpClient` + `FileSource`; range assertions. |
| `core/session` | Versioned sidecar JSON: path, size, mtime, prefix/suffix hash, session URI, bytes accepted, drive file id. Atomic write. | `SessionStore` interface; temp-file impl. |
| `core/secrets` | Vault header + AES-256-GCM + PBKDF2; refresh token only. | `SecretStore` interface; in-memory host impl. |
| `core/hash` | Streaming MD5/SHA-256 over the file; one pass; store result in the session. | Test vectors; sparse fake file. |
| `platform/curl_http` | libcurl easy handle, CAINFO, verifypeer/host=2, progress/abort. | Replaced by fake in host tests. |
| `platform/nx_fs` | `stat`/`fseeko`/`ftello` with 64-bit `off_t`, `pread`-style reads, `sdmc:` paths. | `FileSource` interface; host file impl. |
| `platform/nx_vault` | mbedTLS + `csrngGetRandomBytes`/`randomGet`; optional SPL key. | `SecretStore`; host fake. |
| `ui/nro` | EGL/GLES or SDL2, file browser, device-code card, progress, cancel, sleep lock. | Manual console test only. |
| `tests/host` | Fake 200/Location, 308/Range, 503-then-308, 404, 401, slow OAuth, malformed JSON, 40 GiB sparse file. | `make host-test`, no libnx. |

Seam rules that prevent a Checkpoint-style rewrite:

1. `HttpClient` takes a `FileSource` slice, not a path. The fake can return a
   40 GiB sparse file without allocating 40 GiB.
2. `DriveUploader` never reads the file itself; it asks for `[offset, length)`.
   This makes resume, retry and range tests deterministic.
3. The session sidecar is the only persisted state. If it is missing or the
   file identity changed, start a new session; never guess.
4. The UI observes counters/atomics only. It cannot send a chunk or construct a
   header.
5. Hash before upload and persist the digest. Hashing during a resumable upload
   is wrong unless the resumed prefix is re-hashed; the simple correct choice is
   one extra sequential read.
6. `ui/nro` is the only file that includes `<switch.h>`; `core/` stays libnx-free
   so it can be built and tested on macOS/Linux.

### 6. Build order and the one console probe that matters

1. **HTTPS GET probe with verification on**: an NRO that fetches
   `https://www.googleapis.com/drive/v3/about?fields=user` with a bundled CA PEM
   and `VERIFYPEER=1`/`VERIFYHOST=2`. This is the first thing to prove; we found
   no shipped NRO with a documented verified-HTTPS run on NS2 (Checkpoint's
   scripts are unchecked, and its HTTP layer disables verification).
2. **Device flow**: request code, display it, poll, refresh, persist the
   encrypted refresh token. Test against Google with a dedicated test account.
3. **1 GiB chunked upload**: create folder, create session, 16 MiB chunks,
   kill Wi-Fi mid-transfer, resume from `Range`, verify `md5Checksum`/`size`.
4. **40+ GiB NUP**: exFAT card, hash pass, chunk pass, sleep lock during the
   transfer, cancel/relaunch, resume, final verification. FAT32 cannot hold the
   file (4 GiB per-file limit), so require exFAT
   ([Microsoft FS comparison](https://learn.microsoft.com/en-us/windows/win32/fileio/filesystem-functionality-comparison#limits)).
5. **UI and hblist materials**: file picker, progress/ETA, error text, README,
   release artifact, console test log.

For the long transfer, acquire a sleep lock with
`appletRequestToAcquireSleepLock` (or disable auto-sleep with
`appletSetAutoSleepDisabled(true)`) and release it on exit/cancel
([applet.h](https://github.com/switchbrew/libnx/blob/b156b4774fb2df7b93402169509266da7547fc4c/nx/include/switch/services/applet.h#L410-L425),
[applet.h](https://github.com/switchbrew/libnx/blob/b156b4774fb2df7b93402169509266da7547fc4c/nx/include/switch/services/applet.h#L868-L880)).
Whether the NS2 applet service honors this under kaiHEN is unverified.

### 7. Unknowns that block a quality claim

- **Verified HTTPS on NS2.** `switch-curl` is built against libnx's `ssl`
  service, but we found no NS2 NRO with a documented verified-HTTPS run;
  Checkpoint links curl and still lists scripts/wireless transfer as unchecked.
  Probe first.
- **CA import on NS2.** The backend imports `CURLOPT_CAINFO` via
  `sslContextImportServerPki`; whether the NS2 `ssl` service accepts a full
  Mozilla bundle is not documented. Have a minimal GTS-root bundle as fallback.
- **TLS/curl in a plugin.** FTPD proves plain sockets, not TLS. If a background
  plugin is added later, re-probe.
- **OAuth app review/publishing.** `drive.file` is non-sensitive, but the exact
  consent-screen/branding review for a public client, and whether a shared
  embedded client secret is acceptable for distribution, is a Google policy
  question not answered by the code.
- **SPL device key on NS2.** Checkpoint's console binding may fall back to the
  serial number or passphrase-only; none of those paths is validated here.
- **Google maximum chunk size.** Only the 256 KiB multiple is documented; the
  practical maximum is unverified. 16 MiB is a safe starting point.
- **hblist acceptance.** No published criteria or CI; maintainer discretion.
- **Long-run stability.** A 40+ GiB read from exFAT, hours of Wi-Fi, and the
  sleep lock have no NS2 precedent in these repos.

### Pinned sources for this addendum

- kaiHEN `9aa3716`: <https://github.com/ouncebrew/kaihen/tree/9aa371668e95e29c185bf6d31293aa13a0503a60>
- ounce-devkit `5e95759`: <https://github.com/ouncebrew/ounce-devkit/tree/5e957599bd498643d82e5470aec80da67a12685d>
- libounce `32e7ac4`: <https://github.com/ouncebrew/libounce/tree/32e7ac414ee1cd98922f66a059be5a85e99feea5>
- kaihen-ftpd-plugin `e91bdec`: <https://github.com/NerdsMcGee/kaihen-ftpd-plugin/tree/e91bdec0d7d17ca217012c63d12b3c7a358a0f99>
- Checkpoint switch2 `9872496`: <https://github.com/wowilookgood/Checkpoint/tree/9872496367323816b336ed3f2927ab09dcba07cf>
- OunceShell `b2655ca`: <https://github.com/kurumuz/ounceshell/tree/b2655caf6f8e48084bde84f18c28f834358f8286>
- hblist `ce1303f`: <https://github.com/ouncebrew/hblist/tree/ce1303fcc124b49058d502876d1fecf6ff8c9aa4>
- devkitPro pacman-packages `5c46517`: <https://github.com/devkitPro/pacman-packages/tree/5c46517a8a1a1f0939a90b8068655ea00fa125b9>
- libnx `b156b47`: <https://github.com/switchbrew/libnx/tree/b156b4774fb2df7b93402169509266da7547fc4c>
- Google Drive upload docs: <https://developers.google.com/workspace/drive/api/guides/manage-uploads>
- Google device flow: <https://developers.google.com/identity/protocols/oauth2/limited-input-device>
- Google Drive scopes: <https://developers.google.com/workspace/drive/api/guides/api-specific-auth>
