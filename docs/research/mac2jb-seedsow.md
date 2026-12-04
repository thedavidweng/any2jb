# mac2jb · CivSwitch FS · Seedsow · Artemis · kaiHEN

Research note, 2026-11-22. Scope: a Switch 2 on firmware 23.0.1 that already
entered `kaiHEN` through Civilization VII + CivSwitch, has Checkpoint installed,
and wants to stop using the physical Civilization VII cartridge and use
**Seedsow Lullaby** as the entry point instead. The question under test is
whether `cpypwn/mac2jb` can automatically install alula's **Artemis Launcher**
from a save the user creates in their own Seedsow copy, rather than importing
someone else's complete save — and which session state that actually requires.

No console, USB device or network send was used for this note. Everything below
is one of:

- **Documented** — stated by the project's own README/release/source comment.
- **Code** — read from a specific upstream commit or this repository.
- **Inference** — derived from those two, labelled where it matters.
- **Unknown** — no first-party evidence found; do not infer from Switch 1.

---

## 0. Short answer

| Question | Answer |
| --- | --- |
| Does current mac2jb (**v0.9.1**) let a user install an Artemis launcher save? | **No public GUI or CLI path.** The save-installer code and its Node host/tool scripts still exist and can run the install manually, but the v0.9.1 GUI has no call site for it, there is no public `mac2jb` subcommand, and the README no longer documents bundled launcher saves. §10 is the exact internal-script runbook. |
| Did mac2jb **v0.8.2** have this? | **Yes.** Stage 5 “Launcher saves” exposes `Install seedsowhax (demo)` and `Install seedsowhax (full game)`, gated on a held-RPC `4/4` session. |
| Does the **full-game** installer import someone else's save? | **No.** It pulls the console's own full-game save, verifies it, patches its `autosave.dat` and replaces slot 1 with the patched autosave, adds the launcher files, writes back and re-reads. The author's demo save is explicitly not written to the full game. |
| Does the **demo** installer import someone else's save? | **Yes, effectively.** It writes alula's complete demo save (including `save9999.dat`, `saveg.dat`, `system.dat`), so demo progress is replaced. |
| Is a **CivSwitch FS 4/4 held session** required? | Not specifically CivSwitch FS, but **a `4/4` held-RPC session is required** for the SaveKit write. It can be ns2jb/SmileBASIC or CivSwitch FS. A `kaiHEN` session (including the semi-untethered CivSwitchFS-kaiHEN trigger) is **not** a held-RPC session. |
| Can a `kaiHEN` console install the save through Checkpoint? | **Not a mac2jb path, and unverified.** The unofficial Switch 2 Checkpoint fork validates backup only; restore is explicitly “not checked yet”. mac2jb never drives Checkpoint. |
| Is `Y` and HTTP `8080` real? | **Yes.** The Artemis launcher menu maps `Y` to the HTTP server on port `8080`; `GET /status` returns `n2h HTTP server (…)`. |
| Is “semi-untethered” real? | **Yes, but it is not persistence across reboot.** kaiHEN lasts until the console restarts. After a restart the entry game must run again (Civ VII *Load Game*, or Seedsow + `A`/`Y`). The Seedsow uploader is labelled experimental and mac2jb says it does not verify FS escalation. |

The practical consequence: **the launcher-save install and the kaiHEN boot are
two different capabilities in two different mac2jb generations.** v0.8.2 owns
the installer; v0.9.x owns kaiHEN. Upgrading to v0.9.1 removes the installer UI
without replacing it.

---

## 1. Version and lock

| Item | Value | Evidence |
| --- | --- | --- |
| any2jb's pinned mac2jb reference | `717022b8a91a713be41a02b5e131d3229dd8b00a` (**v0.8.2**) | [`internal/manifest/profiles.json:183-184`](../../internal/manifest/profiles.json); [`docs/external-projects.md:24`](../external-projects.md) |
| Latest upstream at 2026-11-22 | **v0.9.1**, commit `c07d90d9e76998432c9f5d14d4b98980ea042151`, published 2026-11-21 | [v0.9.1 release](https://github.com/cpypwn/mac2jb/releases/tag/v0.9.1) |
| v0.9.0 | kaiHEN made the main flow; “keep SaveKit available for user-supplied saves” | [v0.9.0 release](https://github.com/cpypwn/mac2jb/releases/tag/v0.9.0) |
| v0.9.1 | “update the bundled CivSwitchFS kaiHEN files”; “add experimental semi-untethered actions to the Civilization VII and Seedsow Lullaby setup windows” | [v0.9.1 release](https://github.com/cpypwn/mac2jb/releases/tag/v0.9.1) |

The repository's own workflow note already identifies this split:
any2jb's baseline is v0.8.2, while the console work in question was done with
**v0.9.1** ([`docs/mac2jb-workflow-feedback.md:9`](../mac2jb-workflow-feedback.md)).

---

## 2. The chain, separated into five stages

Confusing these stages is the source of most wrong instructions.

1. **FS acquisition.** A game-side exploit obtains an elevated `fsp-srv`
   handle. CivSwitchFS describes this as “access to FS privileges through an
   elevated fsp-srv handle”, running inside the CivSwitch Remote JS Loader
   ([pinned s8n README:6](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L6)).
2. **Held RPC (4/4).** The ns2jb/CivSwitch FS host exposes that filesystem
   over a local RPC session. mac2jb's SaveKit and save installers need “a
   verified held RPC run” ([`scripts/gui-savekit-tools.cjs:199-224`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit-tools.cjs#L199-L224)).
3. **Save write.** SaveKit pulls a verified backup, writes only confirmed
   files, and re-reads to prove the result
   ([`scripts/gui-savekit.cjs:922-935`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L922-L935)).
4. **Artemis Launcher save.** The written save boots the game into alula's
   launcher menu, which can start an HTTP Lua server on `8080`.
5. **kaiHEN.** A separate acquisition payload uses the game/FS state to start
   the homebrew environment. kaiHEN itself is not a save installer and does not
   provide RPC ([kaiHEN README](https://github.com/ouncebrew/kaihen/blob/main/README.md)).

CivSwitchFS-kaiHEN chains stages 1 and 5: “The FS access can be chained into a
full kaiHEN boot” and “CivSwitchFS is semi-untethered, RPC was fully removed”
([pinned README:6-8](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L6-L8)).
So a console in that state has FS and kaiHEN, but **no held RPC**, and therefore
no mac2jb SaveKit.

---

## 3. What the Artemis installer actually does

### 3.1 Full game: built from the user's own save

`installArtemis(run, 'seedsow', 'full')` in v0.8.2:

1. stages alula's pinned launcher files (Lua/HTTP/loader/font);
2. pulls the console's existing full-game save and verifies it
   ([`scripts/gui-savekit.cjs:880-904`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L880-L904));
3. for the full game, calls `stageFullSeedsow(extracted, backup)`
   ([`:905-906`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L905-L906));
4. writes and verifies only the resulting files
   ([`:922-935`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L922-L935)).

`stageFullSeedsow` requires the backup to contain `autosave.dat`, `saveg.dat`,
`system.dat`, `save0001.dat`, `save0001.png` and `save0001_s.png`; it removes the
demo's `save9999.dat`/`saveg.dat`/`system.dat` from the staged set, patches the
user's `autosave.dat` (BOWS v1003) so the script caret points at
`save:/inject.asb`, writes the same patched bytes as `save0001.dat`, and adds
`inject.asb`
([`scripts/seedsow-full-save.cjs:146-160`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/seedsow-full-save.cjs#L146-L160)).
The patch refuses a save whose script is not `system/script.asb` or
`save:/inject.asb`, and refuses a non-BOWS-v1003 autosave
([`:18-22`, `:73-78`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/seedsow-full-save.cjs#L18-L22)).

The active slot 1 is replaced even if it held progress different from the autosave. Its original contents are in the verified backup.

The upstream rationale is explicit: “The full game needs its own original v1003
save … Do not restore a demo save to the full game”, and the builder “preserves
the original game's save data”
([`integrations/artemis/README-seedsow-full-showcase.txt:3-16`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/integrations/artemis/README-seedsow-full-showcase.txt#L3-L16)).

The same fork that mac2jb pins for the full-game patch states why demo offsets
carry over: “The full game and demo share identical main/SDK binaries, so all
exploit offsets carry over unchanged”
([soniciso1 `build_fullgame.py:2-6`](https://github.com/soniciso1/switch-artemis-launcher/blob/d85feedc78cc06f86a648f7451fc52891be3d876/tools/build_fullgame.py#L2-L6)).

**Conclusion:** for the full game, mac2jb does **not** import someone else's
complete save. It starts from the user's own autosave and keeps the original slot 1 in the backup. This is the
one part of the claim that is true — but only in the v0.8.2 UI, and only with a
held-RPC session.

### 3.2 Demo: alula's complete save is written

For the demo, `installArtemis` stages the upstream (or bundled) launcher save
and plans every file, including `save9999.dat`, `saveg.dat` and `system.dat`.
The generic warning applies: “installation can replace game progress and
settings” ([v0.8.2 README:249-255](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L249-L255)).
ns2-savekit's separate kit is more explicit: it rebuilds `save9999.dat` from the
game's own suspend save rather than writing the author's
([`docs/ARTEMIS-LAUNCHER.md:44-58`](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/ARTEMIS-LAUNCHER.md#L44-L58)),
but mac2jb's demo path is the bundled/upstream complete save. So “from my own
save” is **not** true for the demo path.

### 3.3 v0.9.1 removed the user-facing installer

v0.9.1 still contains `installArtemisSave` in the session model
([`gui/SessionModel.swift:1348`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/SessionModel.swift#L1348)),
but code inspection of the v0.9.1 tree finds **no call site**: the only match for
`installArtemisSave(` is the definition, and the v0.9.1 README no longer has the
“bundled game saves” section. Compare v0.8.2, where the buttons are wired
([`gui/ContentView.swift:2027-2030`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift#L2027-L2030)).
The v0.9.0 release note's phrase “keep SaveKit available for user-supplied
saves” matches this removal. A technical user can still invoke the retained
host script by hand (`node scripts/gui-savekit.cjs <held-run> --artemis seedsow
full`), but that is undocumented, unsupported, and still requires the held run;
it is not a mac2jb feature in the released UI. §10 gives the exact command
sequence, including the CivSwitch FS host that produces `<held-run>`.

Also gone from v0.9.1 is a public start button for the CivSwitch FS and Seedsow
FS hosts: the models remain, but the only `.start(consoleAddress:)` call sites
are the ordinary CivSwitch transfer, kaiHEN, and Seedsow kaiHEN
([`gui/ContentView.swift:972,1499,1673`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/ContentView.swift#L972)).
The FS host can still be attached if a run already exists (“Find open RPC”), and
the old host integration is retained, but there is no v0.9.1 UI that starts it.

### 3.4 Prerequisites the installer enforces

| Requirement | Evidence |
| --- | --- |
| A held-RPC, `4/4`-verified run (`phase == .rpcHeld`, `postRun.heldConfirmed`) | v0.8.2 [`gui/SessionModel.swift:545-553`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/SessionModel.swift#L545-L553) |
| The game has created a save archive; otherwise `SAVE_ABSENT` | [`scripts/gui-savekit.cjs:382-393`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L382-L393) |
| Account selection is never guessed when multiple accounts exist | [`scripts/gui-savekit.cjs:882-890`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L882-L890) |
| A complete, identity-bearing backup; `space=User type=Account rank=0 index=0` | [`scripts/gui-savekit.cjs:891-896`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L891-L896) |
| The full game's v1003 autosave must have a recognised script | [`scripts/seedsow-full-save.cjs:73-78`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/seedsow-full-save.cjs#L73-L78) |
| The demo checks for launcher conflicts. The full-game write plan can replace differing launcher files, including `core.lua`. | [`scripts/gui-savekit.cjs:909-920`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L909-L920) |

The “game fully closed” condition comes from SaveKit's own operational note:
Repeated save opens can interrupt the host; if RPC is lost, the console must be
restarted ([v0.8.2 README:293-295](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L293-L295)).

### 3.5 Which title IDs

| Edition | Title ID | Support |
| --- | --- | --- |
| Seedsow Lullaby **demo** | `010042d022aea000` | alula upstream; mac2jb demo installer; ns2-savekit demo installer (hardware-verified) |
| Seedsow Lullaby **full game** | `0100ee5021c9e000` | alula upstream **does not support it**; mac2jb full-game patch; **not hardware-verified** |

Sources: alula [supported games](https://github.com/alula/switch-artemis-launcher/blob/master/README.md#supported-games);
ns2-savekit [`ARTEMIS-LAUNCHER.md:13-17`](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/ARTEMIS-LAUNCHER.md#L13-L17);
ns2-savekit [RESULTS.md:8-11](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/RESULTS.md#L8-L11)
(which records the full game as `0100ee5021c9e000`); any2jb's own constants
([`internal/artemis/catalog.go:18-25`](../../internal/artemis/catalog.go)); and the
titledb-backed table in
[DialingSpoon527 compatibility.md](https://github.com/DialingSpoon527/seedsow-lua-editor/blob/main/docs/compatibility.md#applicationtitle-ids-research-checked-2026-10-26).

Note a conflicting claim: `rushinz/seedsow-semi-untethered` says the demo is
`010075901ad6b000` and the full game `010075801ad6a000`
([README:6](https://gitlab.com/rushinz/seedsow-semi-untethered/-/blob/main/README.md)).
Those IDs are not corroborated by alula, ns2-savekit, or titledb. Do not use
them for a save target; a title-ID mismatch is exactly the kind of input the
installer refuses.

---

## 4. kaiHEN from Seedsow

### 4.1 What the console needs

mac2jb v0.9.1 lists the Seedsow prerequisite as “a compatible Artemis launcher
save with HTTP mode available” and “a Switch SD card formatted FAT32 or exFAT”
for kaiHEN ([README:13-17](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L13-L17)).
The Seedsow section then says: “open your existing Artemis launcher save in
Seedsow Lullaby and press **Y** to enter HTTP mode … start the jailbreak”
([README:180-185](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L180-L185)).

The pinned Seedsow host (Malev0's `seedsow-fs-kaihen`) states the same: “A
Switch 2 with Seedsow Lullaby Demo/Full Game installed, with alula's seedsow
save”, a PC with Node 20+, and the SD card inserted
([README:16-21](https://github.com/Malev0/seedsow-fs-kaihen/blob/main/README.md#L16-L21)).
It runs from the game's HTTP server: launch Seedsow, press **Y**, press Start
([README:96-105](https://github.com/Malev0/seedsow-fs-kaihen/blob/main/README.md#L96-L105)).
mac2jb's wrapper passes only the console IP and the staged kaiHEN directory to
`ns2-run.cjs`
([`integrations/seedsow-kaihen/launch.cjs:165-170`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/seedsow-kaihen/launch.cjs#L165-L170)).

### 4.2 The launcher menu, Y, 8080, and /status

- `Y` is key code `113` in alula's menu; `MINUS` is `114`
  ([`common/inject.lua:5-11`](https://github.com/alula/switch-artemis-launcher/blob/master/common/inject.lua#L5-L11)).
- `Y` calls `launch("http")`; the menu prints “Y : HTTP server”
  ([`common/inject.lua:162-171,180-183`](https://github.com/alula/switch-artemis-launcher/blob/master/common/inject.lua#L162-L171)).
- The HTTP server binds port `8080`
  ([`common/http.lua:11`](https://github.com/alula/switch-artemis-launcher/blob/master/common/http.lua#L11)).
- `GET /` or `GET /status` returns `n2h HTTP server (<game_id>)` and the
  supported routes `POST /eval`, `PUT|POST /save`, `DELETE /delete`
  ([`common/http.lua:204-210`](https://github.com/alula/switch-artemis-launcher/blob/master/common/http.lua#L204-L210)).

So `curl http://<console>:8080/status` is a **real diagnostic**, but it is not a
step the user must perform and it does not prove FS escalation. mac2jb uses it
internally: the Seedsow FS host sends `GET /status`, requires
`n2h HTTP server (seedsow|nora2)`, then sends a `POST /eval` profile probe
([`integrations/artemis-fs/fs-host.cjs:100-160`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/integrations/artemis-fs/fs-host.cjs#L100-L160)).
That probe verifies the Lua runtime and SDK offsets; it is not a save installer.

### 4.3 Semi-untethered, precisely

There are two different “semi-untethered” paths and neither survives a reboot.

**Civilization VII (v0.9.1).** The setup window's “Semi-untethered ·
experimental” installs a persistent kaiHEN trigger; later *Load Game* launches
run without the Mac host ([README:166-168](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L166-L168)).
The upstream chain says all later Civ 7 starts “automatically acquire FS then run
kaiHEN” ([pinned s8n README:68](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L68)),
and “HEN lasts until the console restarts. To use homebrew again after a restart,
go into Civ7 and hit load again” ([:72](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L72)).
This path still needs the Civilization VII cartridge and *Load Game* after every
reboot.

**Seedsow (v0.9.1, experimental).** mac2jb's “Semi-untethered · experimental”
uploads rushinz's 14 Lua modules through the existing Artemis HTTP server. It
“requires an existing Artemis save in HTTP mode”, tells the user to back up the
save, and says “uploading its scripts does not verify FS escalation”
([README:187-190](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L187-L190)).
After the one-time upload the chain runs on-console: launch Seedsow, press `A`
(or `Y` for the normal PC flow), wait for `KH: === READY! ...`, close Seedsow,
then hold `R` while opening a native game
([rushinz README:8,18,49-57](https://gitlab.com/rushinz/seedsow-semi-untethered/-/blob/main/README.md);
[Malev0 README:123-153](https://github.com/Malev0/seedsow-fs-kaihen/blob/main/README.md#L123-L153)).
Malev0's README recommends uploading to a **second profile** so the main
profile's launcher save stays clean, and warns of brick risk in both the
PC-driven and console-only variants
([README:8-12,130-133](https://github.com/Malev0/seedsow-fs-kaihen/blob/main/README.md#L8-L12)).

So “semi-untethered” means **no PC host after setup**, not “no game launch”.
Every cold boot still requires the entry game and the correct button press.

### 4.4 mac2jb's kaiHEN path exposes no RPC

kaiHEN's own README says HEN is started from acquisition tools and that holding
**R** on a native game reaches hbmenu; it does not describe an RPC service
([kaiHEN README](https://github.com/ouncebrew/kaihen/blob/main/README.md)).
CivSwitchFS-kaiHEN says RPC was “fully removed” ([:8](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L8)).
mac2jb's SaveKit gate requires a held RPC run and a host process that is still
running ([v0.8.2 `SessionModel.swift:545-553`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/SessionModel.swift#L545-L553)).
Therefore **you cannot install the Artemis save while the console is in the
kaiHEN state produced by the semi-untethered trigger**. You need a separate
FS/RPC acquisition (ns2jb or CivSwitch FS), or a kaiHEN-native save tool that
mac2jb does not provide.

The Seedsow FS host is not a way around this bootstrapping problem: it requires
an existing Artemis save in HTTP mode, and v0.8.2's README says it “does not
install or replace the save”
([README:270-274](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L270-L274)).
v0.8.2 also refuses to install the Seedsow target when attached through the
Seedsow FS host (`canInstallSeedsowTargetSave` excludes `isAttachedArtemisFS`,
[`SessionModel.swift:555-556`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/SessionModel.swift#L555-L556)),
so the host cannot overwrite its own launcher save.

---

## 5. Actual installation paths

### Path A — cartridge-free, if SmileBASIC 4 is available (recommended)

1. Install **Seedsow Lullaby full game** (or demo) and launch it once so the
   console creates a save; close it fully. This is the `SAVE_ABSENT` boundary:
   without an archive the installer refuses and changes nothing.
2. Use **mac2jb v0.8.2**, not v0.9.1, for this step. Select **Jailbreak with
   ns2jb**, host **kurumuz** (or Cellenseres/Astral), and reach **4/4 with RPC
   held**. Requirements: SmileBASIC 4 full 4.4.9 or demo 4.4.6, SmileBASIC on
   internal storage with >20 MiB free in its save, firmware 23.0.1, USB,
   Ethernet
   ([v0.9.1 README:7-11](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L7-L11);
   [v0.8.2 README:5-11](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L5-L11)).
3. In the held-RPC panel choose **Install seedsowhax (full game)** (or demo),
   then select the owning console account. mac2jb pulls and verifies your save,
   patches it, writes, and re-reads
   ([v0.8.2 `ContentView.swift:2027-2032`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift#L2027-L2032)).
4. Finish the session. Launch Seedsow; the launcher menu appears. Press **Y**
   to start HTTP on `8080`; optionally verify with `GET /status` from the Mac.
5. Install/start kaiHEN with **v0.9.1**:
   - PC-driven: **Jailbreak with Seedsow Lullaby**, enter the console IP, confirm
     HTTP mode, start; or
   - no PC after setup: **Semi-untethered · experimental** in the Seedsow setup
     window, after backing up the save.
6. After kaiHEN reports installed, close Seedsow, hold **R** while opening a
   native Switch 2 game. On a first-ever launch the game may start normally
   while HEN records its policy; close it and repeat
   ([v0.9.1 README:192-195](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L192-L195)).

If SmileBASIC is not owned, Path A is unavailable. That is the honest blocker:
the cartridge-free install needs *some* FS/RPC acquisition, and mac2jb's only
documented non-cartridge one is ns2jb via SmileBASIC.

### Path B — one more cartridge session

1. Ensure the plain **CivSwitch Remote JS Loader** is the saved trigger and it
   shows `Awaiting payload`. If the semi-untethered kaiHEN trigger is installed,
   it auto-runs FS + kaiHEN and no longer stops at that prompt; v0.8.2's FS path
   expects the loader, and its README says to restore the original CivSwitch
   trigger first
   ([v0.8.2 README:218-245](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L218-L245)).
   mac2jb's own kaiHEN installer backs up the Civ VII saves before replacing the
   trigger ([`integrations/civswitchfs-kaihen/launch.cjs:125-137`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/launch.cjs#L125-L137)),
   so the pre-trigger backup is the thing to keep.
2. With v0.8.2: **Jailbreak with CivSwitch** → FS jailbreak → 4/4 held RPC.
3. Install seedsowhax (full game), finish, test Seedsow + Y.
4. Rebuild the kaiHEN trigger if desired, then drop the cartridge.

This path uses the cartridge **once more** for the save write. It is the only
mac2jb-documented way to migrate when SmileBASIC is not available. For the
v0.9.1 internal-script route, a **live chat loader** is enough and the saved
kaiHEN trigger need not be replaced; §10 gives those exact commands.

### Path C — demo only

The demo is the configuration alula actually supports and the one ns2-savekit
installed and verified on hardware (v1 demo, 2026-11-01)
([`ARTEMIS-LAUNCHER.md:13-17`](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/ARTEMIS-LAUNCHER.md#L13-L17)).
The trade-off is that mac2jb's demo installer writes alula's complete save, so
demo progress is replaced. Do **not** restore that demo save to the full game.

### Path D — kaiHEN + Checkpoint only

Not a supported installation. The Switch 2 Checkpoint fork is an unofficial
`Checkpoint-hen.nro`; its README says backup was checked but “Not checked yet:
restore, docked mode, scripts, wireless transfer, and the FTP, MTP and HTTP log
servers”
([fork README:3-13](https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md#L3-L13)).
mac2jb has no kaiHEN save-installer path, and the Artemis launcher save is not a
`Checkpoint`-generated artifact. Treat this as unverified; if it is attempted,
it is outside mac2jb and needs its own backup and recovery plan.

---

## 6. Failure boundaries

| Boundary | Observed behaviour / evidence |
| --- | --- |
| No save archive yet | `SAVE_ABSENT`: “Launch … once, create a save, close the game fully, then start a fresh held RPC session and retry. No files were changed.” ([`gui-savekit.cjs:382-393`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L382-L393)) |
| Wrong edition for the package | demo/full packages are title-specific; the full patch uses title `0100ee5021c9e000` and pulls `space=User type=Account rank=0 index=0` ([`gui-savekit.cjs:883-896`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L883-L896); [`packaging/ArtemisLauncher-seedsow-full.json:6-8`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/packaging/ArtemisLauncher-seedsow-full.json#L6-L8)) |
| Multiple accounts / wrong account | no account is guessed; the selected account must own the save ([`gui-savekit.cjs:882-890`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L882-L890)) |
| Existing launcher is partial or differs | the demo checks for conflicts before writing. The full-game write plan can replace differing files. Keep the verified backup ([`gui-savekit.cjs:909-920`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L909-L920)) |
| Full-game autosave is not v1003 or has an unexpected script | refused; no files changed ([`seedsow-full-save.cjs:18-22,73-78`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/seedsow-full-save.cjs#L18-L22)) |
| Write/read-back verification fails | “Keep the backup and restart the console”; no automatic retry ([`gui-savekit.cjs:929-935`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/scripts/gui-savekit.cjs#L929-L935)) |
| Demo save restored to the full game | explicitly forbidden: “Do not restore a demo save to the full game” ([showcase README:3-5](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/integrations/artemis/README-seedsow-full-showcase.txt#L3-L5)) |
| kaiHEN active, no RPC | SaveKit and launcher installs are unavailable; CivSwitchFS-kaiHEN removed RPC (pinned [README:8](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L8)) |
| Seedsow FS host attached | It cannot install or replace the save, and the seedsow target install is disabled for that attachment ([v0.8.2 README:270-274](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md#L270-L274); [`SessionModel.swift:555-556`](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/SessionModel.swift#L555-L556)) |
| Missing or wrong kaiHEN SD files | the chain refuses with `SD files missing: …` ([pinned s8n README:91-92](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L91-L92)) |
| Full-game patch hardware result | **Unknown.** The code is unit-tested, but the pinned build note still says full-game installation “still need[s] a console test” ([showcase README:18](https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/integrations/artemis/README-seedsow-full-showcase.txt#L18)); ns2-savekit refuses full games entirely ([`ARTEMIS-LAUNCHER.md:16`](https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/ARTEMIS-LAUNCHER.md#L16)) |
| Seedsow semi-untethered upload | experimental; “uploading its scripts does not verify FS escalation” ([v0.9.1 README:187-190](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L187-L190)); Malev0 warns of brick risk and recommends a second profile |
| Firmware | the tested configuration is 23.0.1; CivSwitchFS-kaiHEN says “Do not use on lower firmware” and pins kaiHEN 20261117.1 (pinned [README:22-27](https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md#L22-L27)) |

---

## 7. Key-claim verification

The claims below are the ones in the question/answer under review, restated
compactly; the verdict is about the statement as restated, not about any
wording not shown here. “Verdict” describes whether the claim survives
first-party evidence.

| # | Claim | Verdict | Why |
| --- | --- | --- | --- |
| 1 | “mac2jb can automatically install Artemis Launcher from a normal Seedsow save you create, without importing someone else's complete save.” | **Partly true; version- and edition-dependent** | v0.8.2 full-game path: true, it patches your own save. Demo path: false, it writes alula's complete demo save. v0.9.1: installer UI is gone. Always needs a held-RPC 4/4 session. |
| 2 | “It needs a CivSwitch FS 4/4 held session.” | **Imprecise** | It needs *a* `4/4` held-RPC session; CivSwitch FS is one source, ns2jb/SmileBASIC another. The Seedsow kaiHEN boot itself needs no held session. v0.9.1 has no public CivSwitch FS start button. |
| 3 | “FS and kaiHEN are separate; FS is the prerequisite.” | **Correct in direction** | CivSwitchFS obtains FS, then chains kaiHEN; kaiHEN is not FS acquisition and exposes no RPC. Semi-untethered removes RPC. |
| 4 | “Demo title is `010042d022aea000`, full game is `0100ee5021c9e000`; both install.” | **IDs correct; install support differs** | alula supports the demo only. mac2jb adds a full-game patch from your own save, but it is unit-tested, not console-verified, and is not exposed in v0.9.1. |
| 5 | “After install, press Y; HTTP is on 8080; check /status.” | **Correct, with a caveat** | `Y` → `launch("http")`, port 8080, `GET /status` returns the banner. `/status` is a diagnostic; it does not prove FS or save state. |
| 6 | “It can be semi-untethered, so no Mac/cartridge afterwards.” | **Half true** | No PC after setup; still the entry game after every reboot, and still the cartridge for the Civ VII variant. The Seedsow variant requires an existing Artemis save first and is experimental. |
| 7 | “Checkpoint can handle the save install/restore.” | **Not supported** | Checkpoint's NS2 fork validates backup only; restore is explicitly unchecked. mac2jb never drives it. Use it for backup, not as the installer. |

### 7.1 What is definitely wrong

- **“v0.9.1 can do the launcher install from the UI.”** It cannot; the call
  sites are absent. Use v0.8.2 for that step or wait for upstream to re-expose it.
- **“A normal save is enough; no special session.”** A normal save is the
  *input*, but the write requires a verified held-RPC session and a complete
  backup. A save alone does nothing.
- **“kaiHEN counts as the held session.”** It does not; the semi-untethered
  trigger removed RPC (pinned s8n README:8).
- **“Demo and full game use the same installer.”** They are separate packages
  and separate code paths; the demo save must not be restored to the full game.
- **“The rushinz title IDs are the Seedsow IDs.”** They contradict alula,
  ns2-savekit, titledb and any2jb's own catalog.

### 7.2 What cannot be confirmed

- **Full-game Artemis installation on hardware.** The code path exists and is
  unit-tested; the pinned build note says it still needs a console test. No
  hardware evidence log for the full game was found.
- **Checkpoint restore on Switch 2.** Explicitly unchecked by the fork.
- **Seedsow semi-untethered FS escalation.** mac2jb only uploads scripts and
  says it does not verify escalation; rushinz claims on-console success, but that
  is the uploader's own claim.
- **`/status` as proof of readiness.** It only proves an HTTP server answered
  with a banner; mac2jb's FS host additionally probes Lua and SDK offsets.
- **A supported cartridge-free path without SmileBASIC.** No first-party mac2jb
  path was found. The remaining options are unsupported (manual FS host,
  Checkpoint restore, on-console scripting).

---

## 8. What any2jb currently implements

This is context, not a recommendation to change code.

- **Pinned reference is v0.8.2** (`717022b8…`), so any2jb inherits the *older*
  launcher-save model, not v0.9.1's kaiHEN model
  ([`internal/manifest/profiles.json:183-184`](../../internal/manifest/profiles.json)).
- **Launcher installers exist and are gated SaveKit writes.** The full-game
  package patches the user's verified full-game export, never demo data
  ([`internal/retained/launcher.go:49-55`](../../internal/retained/launcher.go),
  [`:138-160`](../../internal/retained/launcher.go)); the request must be a
  `write` without a caller-supplied source folder
  ([`internal/savekit/savekit.go:61-68`](../../internal/savekit/savekit.go)).
- **any2jb requires an explicit verified export for the full-game patch**
  (`r.BackupFolder`, account match, `User/Account`), unlike upstream's
  auto-pull ([`internal/retained/launcher.go:244-254`](../../internal/retained/launcher.go)).
  The user therefore needs a read-only SaveKit export first.
- **The Seedsow FS host is retained** (`artemis fs`, attach-only; port 8080;
  requires an existing Artemis HTTP launcher) and is flagged experimental
  ([`internal/artemis/fshost.go:52-68`](../../internal/artemis/fshost.go);
  [`docs/cli-parity.md:25-27`](../cli-parity.md)).
- **No kaiHEN support exists in any2jb.** A repository-wide search outside
  `.cache` finds kaiHEN only in research notes, not in Go code, UI, plugins or
  the CLI ([`docs/ns2-dump-research.md:40-49`](../ns2-dump-research.md)).
- **The launcher rows are not hardware-verified.** The parity ledger records
  the seedsow rows as `gated`/`blocked`/experimental, with unit and integration
  tests but no hardware evidence
  ([`docs/parity-ledger.md:262-263`](../parity-ledger.md)).
- **Licensing caveat (repo-internal, not a user blocker here).** The Artemis
  launcher save/source has no supplied root license
  ([`docs/redistribution.md:111-114`](../redistribution.md)), while the package
  manifest currently records `may-ship` for the launcher components; treat the
  redistribution assessment as the stricter statement.

The result: **any2jb can do the v0.8.2-style launcher install (with its export
prerequisite and held-session gate), but it cannot do the v0.9.1 kaiHEN boot.**
The user's console workflow needs mac2jb v0.9.1 for kaiHEN and either mac2jb
v0.8.2 or any2jb for the one-time save install.

---

## 9. Bottom line for this console

1. **Do not expect v0.9.1 to install the Artemis save.** It cannot from the UI.
2. **The install is a one-time FS/RPC operation**, not something kaiHEN can do.
   With SmileBASIC 4, use v0.8.2 + ns2jb 4/4 held RPC; without it, use the
   cartridge one last time through a live plain CivSwitch loader (chat setup,
   or a saved plain trigger) + FS jailbreak. §10 has the exact v0.9.1
   internal-script commands.
3. **Keep the original full-game backup.** The full-game installer replaces
   active slot 1 with the patched autosave. The demo installer writes alula's
   save and applies only to the demo.
4. **After that, Seedsow is the entry point**: press `Y` for HTTP, or let
   mac2jb v0.9.1 run the Seedsow kaiHEN host; optionally upload the experimental
   semi-untethered scripts so no Mac is needed after setup.
5. **Every reboot still needs Seedsow + `A`/`Y` and `R`-hold for hbmenu.**
   kaiHEN ends at restart, and Checkpoint restore is not a validated substitute
   for the installer.

---

## 10. v0.9.1 internal-script runbook: CivSwitch FS → Seedsow full

This section answers the “v0.9.1 retains the full CLI components” correction.
The components are real, but they are **Node host/tool scripts, not public
`mac2jb` subcommands**.

### 10.0 What is and is not a public CLI

- The Swift executable parses only `--finish-update` and `--self-test`
  ([`gui/main.swift:5-10`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/main.swift#L5-L10)).
  There is no `mac2jb civswitch-fs …` or `mac2jb install …` command.
- `mac2jb.command` is the installer/launcher menu (full install, post-bootstrap,
  driver), not a session CLI
  ([`mac2jb.command:32-34`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/mac2jb.command#L32-L34)).
- The usable “CLI” is the exact code the GUI runs:
  `integrations/civswitch/fs-host.cjs` and `scripts/gui-savekit.cjs`, invoked
  with `node`. They are internal/undocumented, but they enforce the same
  digests, stage markers, held-RPC proof and write gate as the app.

Everything below is from the v0.9.1 tree at
`c07d90d9e76998432c9f5d14d4b98980ea042151`. No console was used; the source
preflight (`--check-source`, `verify.cjs --runtime`) passed on that checkout.

### 10.1 Runtime root

`RUNTIME` must be an **absolute** directory containing `node` (optional),
`git`-checked-out `scripts/`, `integrations/`, `vendor/ns2-savekit/` (including
`overlay/` and `tools/`) and `packaging/`. Two valid choices:

1. **A full v0.9.1 source checkout.** Most reproducible:
   ```sh
   git clone https://github.com/cpypwn/mac2jb.git mac2jb-0.9.1
   git -C mac2jb-0.9.1 checkout c07d90d9e76998432c9f5d14d4b98980ea042151
   export RUNTIME="$(cd mac2jb-0.9.1 && pwd)"
   ```
   A bare clone is sufficient for the FS host and SaveKit; `vendor/CivSwitch`
   `node_modules` (needed only by the separate plain-trigger installer) is not
   in the clone.
2. **The app's extracted runtime.** Each app launch extracts a runtime under
   `~/Library/Application Support/mac2jb/Sessions/<UUID>/` and passes it as
   `model.runtime.root` ([`gui/Runtime.swift:49-64`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/Runtime.swift#L49-L64)).
   It contains `node` and the packaged `vendor/ns2-savekit`. Pick the newest
   directory that has both `node` and `scripts/gui-savekit.cjs`. It is removed
   by “Clear past session data”, so do not rely on it long-term.

Use the same `NODE` the app would use: the packaged `$RUNTIME/node` if present,
otherwise a Node 24.22.1 binary (v0.9.1's build pin). CivSwitch upstream only
requires Node 20+.

Console prerequisites for this runbook: **Seedsow Lullaby full game**
installed, launched once so its save archive exists, and fully closed; the
Civilization VII 1.0.0 cartridge plus English (US) USB keyboard if you use the
chat loader; console and Mac on the same LAN. The save write itself runs against
the Seedsow title while Civilization VII is the game holding the FS session.

Preflight (exact, both must pass):

```sh
if [ -x "$RUNTIME/node" ]; then NODE="$RUNTIME/node"; else NODE="$(command -v node)"; fi
"$NODE" "$RUNTIME/scripts/prepare-civswitch-savekit.cjs" --check-source
# expect: {"ready":true,"files":202}
"$NODE" "$RUNTIME/integrations/civswitch/verify.cjs" --runtime
# expect: CivSwitch payload verified: 87 lines, sha256 …
```

`--check-source` verifies the pinned CivSwitch port tree and SaveKit overlay
([`scripts/prepare-civswitch-savekit.cjs:193-196`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/prepare-civswitch-savekit.cjs#L193-L196)).
Do **not** run `prepare-civswitch-savekit.cjs` manually on the source port; the
FS host stages a private copy and calls `prepare()` itself
([`integrations/civswitch/fs-host.cjs:44-63`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L44-L63)).

### 10.2 Plain loader is required; the auto-kaiHEN trigger is not enough

The FS host sends its bridge to the **CivSwitch Remote JS Loader on TCP 9026**
and waits for `Executed successfully`
([`integrations/civswitch/probe.cjs:5-60`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/probe.cjs#L5-L60);
[`fs-host.cjs:200-224`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L200-L224)).
The auto-kaiHEN trigger replaces the CivSwitch trigger stage with the
CivSwitchFS **chain**, not the loader:

- the bootstrap offers the persistent image with `"chain": true`; that image's
  `stage` is the CivSwitchFS chain, not the loader
  ([`persist-bootstrap.js`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/dist/persist/persist-bootstrap.js);
  [`install-image.json`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/dist/persist/install-image.json));
- `installFromTemplate()` splices that image stage into
  `save:/saves/Single/XSTRIG.Civ7Save`
  ([`integrations/civswitchfs-kaihen/upstream/persist/installer.js:180-203`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/persist/installer.js#L180-L203));
- the chain contains no `remote_js_loader` and no `Awaiting payload` server
  (code inspection of
  [`dist/chain.js`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/upstream/dist/chain.js)
  and the extracted image stage), while the loader core is the separate
  `persist/core.js`.

So under the auto-kaiHEN trigger, choosing **Load Game** gives the chain, not
the loader, and `--wait-for-loader` will time out with “The saved CivSwitch
loader did not open within five minutes.” You need a **live plain Remote JS
Loader** for this one FS session. You do **not** have to destroy the saved
kaiHEN trigger to get one.

Preferred: start Civilization VII **normally** and do not load the modified
save (**no Load Game/Continue**, so the saved chain does not run); go to
multiplayer → wireless → create game → host lobby → chat, and use v0.9.1's
**Jailbreak with Civilization VII → Open first-time setup** to send the loader. The chat payload opens the loader on 9026 for this
session. **Do not click Install boot trigger**; that separate action writes the
plain trigger and would replace the saved kaiHEN chain. Skipping it leaves the
auto-kaiHEN trigger intact for later while the live loader serves this FS run
([v0.9.1 README:154-165](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md#L154-L165);
[`gui/CivSwitchModel.swift:20-24,113-127`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/gui/CivSwitchModel.swift#L20-L24)).

If you prefer a **saved** plain trigger instead, click **Install boot trigger**
after the loader is up. That installer uses the bundled `vendor/CivSwitch/core.js`
(the Remote JS Loader), backs up the current save, and overwrites the kaiHEN
chain
([`integrations/civswitch/install-persistent.cjs:280-322`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/install-persistent.cjs#L280-L322)).
It is the same ~20–25 minute chat-XSS step; there is no documented button or
uninstall that turns the persisted kaiHEN chain back into the loader.

Other options, neither a supported mac2jb uninstall:

- Restore the pre-trigger Civ VII save. The kaiHEN installer **backs it up**
  before replacing the trigger
  ([`integrations/civswitchfs-kaihen/launch.cjs:125-137`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitchfs-kaihen/launch.cjs#L125-L137)),
  but v0.9.1 has no restore action for that backup, and Checkpoint's NS2 restore
  is explicitly unchecked.
- Use another console user profile whose Civ VII save still holds the plain
  loader trigger.

With the live chat loader, stay in the lobby and start the FS host; with a saved
plain trigger, open Civilization VII → **Load Game** and wait for
`Awaiting payload`. Do not start the FS host before the 20–25 minute chat
payload finishes: its loader wait is only five minutes, so start it after the
loader is already answering on 9026.

### 10.3 Start the CivSwitch FS host and capture its run folder

Exact arguments, from the host's own usage:

```sh
export SWITCH_IP="192.0.2.11"     # console IPv4
export MAC_IP="192.0.2.12"        # this Mac's LAN IPv4 the console can reach
export LOG="$HOME/Desktop/mac2jb-civfs.log"

"$NODE" "$RUNTIME/integrations/civswitch/fs-host.cjs" \
  "$SWITCH_IP" "$MAC_IP" "$RUNTIME" \
  --wait-for-loader --host-stage-timeout-minutes 10 \
  >"$LOG" 2>&1 &
export HOST_PID=$!
```

- The three positionals are `SWITCH_IPV4 MAC_IPV4 RUNTIME_ROOT`; the optional
  flags are exactly `--wait-for-loader` and
  `--host-stage-timeout-minutes 1..60`
  ([`fs-host.cjs:319-331`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L319-L331)).
- The host stages a private copy under `$RUNTIME/runs/civswitch-fs-<16 hex>/port`,
  patches `civ_bridge.js` with `MAC_IP`, applies the pinned SaveKit overlays and
  writes `.mac2jb-civswitch-savekit.json`
  ([`fs-host.cjs:44-63`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L44-L63);
  [`prepare-civswitch-savekit.cjs:145-160`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/prepare-civswitch-savekit.cjs#L145-L160)).
- It spawns `engine/run.cjs --target civ7 --rpc "$MAC_IP"`; the console dials
  back to `MAC_IP:39380`
  ([`fs-host.cjs:264-268`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L264-L268);
  [`engine/run.cjs:15`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-kit/port/engine/run.cjs#L15)).
- With `--wait-for-loader`, the host probes 9026 until the loader answers. If you
  are using the live chat loader, it is already open; if you are using a saved
  plain trigger, open Civ VII → Load Game within five minutes. The host only
  sends the bridge after the probe succeeds.
- After 4/4, the host emits a single prefixed JSON line:

  ```
  MAC2JB_CIVSWITCH_FS {"type":"held-ready","phase":"held-ready","message":"CivSwitch FS and RPC verified","runPath":"…/runs/civswitch-fs-<hex>/port/engine/runs/switch2-<6 chars>", …}
  ```

  ([`fs-host.cjs:289-292`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L289-L292)).
  The run folder is also printed by `run.cjs` as `Run folder: …` after
  `4/4 verified.` ([`engine/run.cjs:568-573`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-kit/port/engine/run.cjs#L568-L573)).

Wait for it before doing anything else (the host stays alive holding the RPC):

```sh
for _ in $(seq 1 600); do
  grep -q '"type":"held-ready"' "$LOG" && break
  if ! kill -0 "$HOST_PID" 2>/dev/null; then
    echo "FS host exited"; tail -n 30 "$LOG"; exit 1
  fi
  sleep 2
done
grep '"type":"held-ready"' "$LOG" | tail -n 1
export RUN="$(grep '"type":"held-ready"' "$LOG" | tail -n 1 |
  sed -E 's/.*"runPath":"([^"]+)".*/\1/')"
test -d "$RUN" && echo "RUN=$RUN"
```

`RUN` is the `…/engine/runs/switch2-…` folder — **not** the
`civswitch-fs-<hex>` stage root and not the `port` directory.

### 10.4 Run the launcher installer against that run

This is the same worker the v0.8.2 GUI button calls. v0.9.1 exposes no button,
but the dispatch is intact:

```sh
"$NODE" "$RUNTIME/scripts/gui-savekit.cjs" "$RUN" --artemis seedsow full
```

Argument form is exactly `<run> --artemis seedsow|nora|nora1|hamidashi
[demo|full]` ([`scripts/gui-savekit.cjs:1121-1123`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-savekit.cjs#L1121-L1123)).
The worker validates the run first:

- it must match `…/civswitch-fs-<16 hex>/port/engine/runs/switch2-…`;
- `prepare-civswitch-savekit.verifyPreparedRun` must match the stage marker,
  `result.target === 'civ7'` and `result.sourceSha256`;
- `gui-dump.verifiedSession` must still see the held RPC and the 4/4 proof
  ([`scripts/gui-savekit-tools.cjs:199-211`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-savekit-tools.cjs#L199-L211);
  [`scripts/gui-dump.cjs:46-95`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-dump.cjs#L46-L95)).

Do not stop the FS host while this runs. The worker:

1. stages the pinned upstream Artemis files;
2. lists console UIDs;
3. pulls and verifies the user's existing Seedsow **full-game** save;
4. patches its v1003 `autosave.dat`/slot 1 and adds `inject.asb`;
5. writes only the confirmed files and re-reads them
   ([`scripts/gui-savekit.cjs:880-935`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-savekit.cjs#L880-L935)).

Account selection is a **JSON line on stdin**, not a number. If the
`choose-user` event lists more than one UID, type:

```json
{"action":"select-user","uid":"<32 lowercase hex from the users array>"}
```

([`scripts/gui-savekit.cjs:659-683`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-savekit.cjs#L659-L683)).
With one UID it selects automatically. Progress lines are prefixed
`MAC2JB_SAVEKIT `; success ends with a `"type":"complete"` event and exit 0.
The verified backup is under `$RUNTIME/artemis-backups/<game>-<uid8>-…`; copy it
out before clearing an app session runtime.

### 10.5 Stop, and finish the console state

After `gui-savekit` exits 0:

```sh
kill -INT "$HOST_PID"
wait "$HOST_PID"; echo "fs-host exit=$?"
tail -n 5 "$LOG"     # expect a final {"type":"stopped",...}
```

`SIGINT`/`SIGTERM` is forwarded to `engine/run.cjs`; the host waits for
`result.rpc.state === 'closed'` and `result.fs.cleanup.cleanedUp === true`
before emitting `stopped`
([`fs-host.cjs:244-252`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L244-L252);
[`fs-host.cjs:293-299`](https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/integrations/civswitch/fs-host.cjs#L293-L299)).
**Do not use `kill -9`**: it skips that forwarding/verification and can leave
`run.cjs` and the console RPC wedged. If the host fails instead of stopping
cleanly, keep the log and restart the console before another FS attempt
(v0.8.2 README's FS rule, unchanged in the host code).

Then:

1. close Civilization VII normally;
2. launch **Seedsow Lullaby**; the launcher menu should appear;
3. press **Y**; `GET http://$SWITCH_IP:8080/status` should return
   `n2h HTTP server (seedsow)`;
4. use v0.9.1's Seedsow kaiHEN flow, or the experimental semi-untethered upload.

The saved auto-kaiHEN trigger is untouched if you skipped **Install boot
trigger**. If you installed the plain trigger instead and want the auto-kaiHEN
trigger back, re-run the Civilization VII **Semi-untethered · experimental**
action while a loader is open; it will replace the plain trigger with the chain
again.

### 10.6 What can only be internal scripts

| Step | Status |
| --- | --- |
| Start/hold CivSwitch FS and obtain the run folder | **Internal only:** `integrations/civswitch/fs-host.cjs`; no public subcommand. |
| Install Seedsow full launcher save | **Internal only:** `scripts/gui-savekit.cjs <run> --artemis seedsow full`; no v0.9.1 GUI button. |
| Account choice | **Internal protocol:** JSON `select-user` line on stdin. |
| Stop | **Signal:** `SIGINT`/`SIGTERM` to the host; verified clean stop. |
| Get a live plain CivSwitch loader | **Public GUI flow:** first-time setup chat payload (skip Install boot trigger to keep the kaiHEN trigger), or install the plain trigger. The internal `install-persistent.cjs` can only install the saved trigger after a loader is already open. |

### 10.7 First failures to check

| Symptom | Cause / action |
| --- | --- |
| `loader-wait` repeats and ends with “did not open within five minutes” | The console is on the auto-kaiHEN chain (Load Game), the wrong IP/port, the loader was closed, or a firewall blocks 9026. Use the live chat loader or a saved plain trigger; verify `Awaiting payload`. |
| Host reaches the loader but never emits `held-ready` | FS acquisition failed at 1/4–4/4. Keep `$LOG` and the run's `run.log`; restart the console before another attempt. |
| `validRun` says “This is not a staged CivSwitch FS run” | `RUN` is the `civswitch-fs-<hex>` stage root or `port`, not `…/engine/runs/switch2-…`. |
| `validRun` says “A verified, restored 4/4 run … is required” | The FS host stopped, the RPC closed, or the run was not held when `gui-savekit` started. Start the installer only after `held-ready`. |
| `choose-user` never resolves | The worker waits 10 minutes for a JSON line. Send `{"action":"select-user","uid":"…"}` or restart with one console account. |
| The save write fails | The verified backup is kept; restart the console before another save operation. Do not retry in the same held session. |
| The FS host will not stop | Send `SIGINT`/`SIGTERM`, not `SIGKILL`; if it still wedges, restart the console and keep the log. |
| Console cannot reach the Mac | Both must be on the same LAN; allow inbound TCP 39380 to the Mac's Node process. The console dials `MAC_IP`, not loopback. |

---

## Sources

Upstream mac2jb (commit-pinned):

- v0.9.1 README: <https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/README.md>
- v0.9.1 launcher-save code: <https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/gui-savekit.cjs>
- v0.9.1 full-game patch: <https://github.com/cpypwn/mac2jb/blob/c07d90d9e76998432c9f5d14d4b98980ea042151/scripts/seedsow-full-save.cjs>
- v0.8.2 README (bundled saves / FS jailbreak): <https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/README.md>
- v0.8.2 installer UI: <https://github.com/cpypwn/mac2jb/blob/717022b8a91a713be41a02b5e131d3229dd8b00a/gui/ContentView.swift#L2027-L2032>
- Releases: <https://github.com/cpypwn/mac2jb/releases>

Entry points and payloads:

- alula/switch-artemis-launcher (supported games, FAQ, keys, HTTP): <https://github.com/alula/switch-artemis-launcher>
- soniciso1 full-game builder: <https://github.com/soniciso1/switch-artemis-launcher/blob/d85feedc78cc06f86a648f7451fc52891be3d876/tools/build_fullgame.py>
- s8n/CivSwitchFS-kaiHEN (pinned): <https://github.com/s8n/CivSwitchFS-kaiHEN/blob/1ee95504d3fb03c7705071d18773172e48cabe19/README.md>
- Malev0/seedsow-fs-kaihen: <https://github.com/Malev0/seedsow-fs-kaihen>
- rushinz/seedsow-semi-untethered: <https://gitlab.com/rushinz/seedsow-semi-untethered>
- ouncebrew/kaihen: <https://github.com/ouncebrew/kaihen>
- dougchansan/ns2-savekit Artemis doc: <https://github.com/dougchansan/ns2-savekit/blob/9d8ba7ff49e2544a8a4fe575a2f05cea90749218/docs/ARTEMIS-LAUNCHER.md>
- wowilookgood/Checkpoint Switch 2 build: <https://github.com/wowilookgood/Checkpoint/blob/9872496367323816b336ed3f2927ab09dcba07cf/README.md>
- DialingSpoon527 title-ID evidence: <https://github.com/DialingSpoon527/seedsow-lua-editor/blob/main/docs/compatibility.md>

Local any2jb evidence:

- [`internal/manifest/profiles.json`](../../internal/manifest/profiles.json)
- [`internal/retained/launcher.go`](../../internal/retained/launcher.go)
- [`internal/savekit/savekit.go`](../../internal/savekit/savekit.go)
- [`internal/artemis/catalog.go`](../../internal/artemis/catalog.go)
- [`internal/artemis/fshost.go`](../../internal/artemis/fshost.go)
- [`docs/parity-ledger.md`](../parity-ledger.md)
- [`docs/retained-tools.md`](../retained-tools.md)
- [`docs/mac2jb-workflow-feedback.md`](../mac2jb-workflow-feedback.md)
- [`docs/ns2-dump-research.md`](../ns2-dump-research.md)
