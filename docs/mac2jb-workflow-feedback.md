# mac2jb workflow feedback for any2jb

Dated 2026-11-22. Source: one user's end-to-end console workflow and the primary-source research in [NS2 dump research](ns2-dump-research.md). The user completed the console setup with **mac2jb v0.9.1**, not any2jb. This is experience feedback, not a claim that any2jb currently supports these paths.

## Product gaps exposed by the workflow

| Area | Observed behavior | Improvement for any2jb |
|---|---|---|
| Current upstream | The working path was Civilization VII → persistent CivSwitch trigger → semi-untethered kaiHEN. any2jb's baseline is mac2jb v0.8.2. | Track the current mac2jb kaiHEN lifecycle separately from the older held-RPC baseline. Do not present v0.8.2 behavior as current upstream behavior. |
| Trusted tools | The user explicitly preferred hblist and mac2jb upstream links over ad-hoc tools. Checkpoint was preferred to JKSV-NS2; KaiDump remained an explicitly out-of-list choice. | Show upstream URL, exact revision, distribution status and hardware-validation status at the point of tool selection. Separate “listed upstream” from “found but unendorsed.” |
| Save export | Checkpoint on kaiHEN exported saves without SmileBASIC or a new RPC acquisition. Its NS2 restore and built-in network features remain unverified. | Offer a kaiHEN/Checkpoint path where supported. Keep SaveKit's verified backup/export distinctions, but do not require held RPC when the native route is available. Preserve the pre-trigger CivSwitch save separately from the modified live save. |
| NRO delivery | nxlink on port 28280 delivered and launched Checkpoint and KaiDump after FTP was unavailable. | Integrate the official nxlink client or an equivalent adapter. Explain that nxlink writes to hbmenu's working directory and launches immediately, unlike FTP copy-only delivery. Verify release hashes before sending. |
| OunceCake | The user's semi-untethered CivSwitchFS-kaiHEN trigger removes RPC, so its Load Game cannot feed OunceCake. v0.8.2 exposed a CivSwitch FS start button; v0.9.1 removed that public entry while retaining integrations. | Detect the actual loader/retained-RPC contract before enabling OunceCake. Distinguish loader-only, FS-held and FS→kaiHEN states. Do not tell users to reinstall the trigger or downgrade to follow outdated UI instructions. |
| Large-file transfer | OunceShell FTP repeatedly stalled around 20 seconds and REST behavior was inconsistent. rclone's FTP backend also rejected its PASV response. macOS MTP did not discover the console without a working client. | Use the hblist FTPD plugin for large SD transfers and document its reboot requirement. Treat OunceShell as a small-file/control-channel fallback. Test long transfers, REST and server-specific passive-mode behavior on hardware. |
| Cloud upload | Google Drive required OAuth renewal. Direct curl→rclone streaming encountered FTP timeouts; local disk could not hold all dumps at once. | Keep one-file-at-a-time staging or resumable rclone uploads. Check account identity and quota before transfer. Do not assume a streaming pipe is reliable merely because it avoids local storage. |
| Native cloud possibility | Checkpoint's Google Drive/WebDAV scripts are save-only, lack suitable large-file recovery, and are unverified on NS2. | Do not advertise Checkpoint as a generic NUP cloud uploader. The independent NRO design at `~/Development/ns2-drive-uploader` is the exploration path for verified TLS, chunked Drive sessions and protected credentials. |
| eShop expectations | Purchased but uninstalled games cannot be dumped. 90DNS blocks eShop, current Nintendo firmware is newer than the kaiHEN target, and there is no official offline download path. | Ask whether content is already installed before starting a dump flow. Explain the update/eShop tradeoff before suggesting any network change; do not suggest bypassing firmware requirements. |

## UX rules derived from the session

1. **State before action.** Show whether the console is in kaiHEN, loader-only, held-RPC or FS→kaiHEN state and which tools that state can actually run.
2. **Reboot guidance.** Semi-untethered still requires Civilization VII Load Game after reboot; it removes the Mac host, not the trigger action. Do not request Load Game while the current HEN session is already usable.
3. **Source-of-truth labels.** Mark each statement as upstream-documented, hardware-observed or unverified. Compilation and a first-screen launch are not full workflow validation.
4. **Transfer verification.** An nxlink success response is not the same as an FTP readback comparison. Report which verification actually occurred.
5. **Partial artifacts.** Keep incomplete local/remote files visibly separate from complete NUPs and do not overwrite different existing content without confirmation.
6. **Archive format.** Use NUP for archival when the dumper includes all required programs. KaiDump 1.0.4 NUPs omit the Switch 2 program in Switch 2 Edition titles. Keep a complete extracted copy for those titles. Hash verification covers only files inside the archive. Use NSP for compatible emulator play. [KaiDump 1.0.4 release notes](https://github.com/BlafKing/KaiDump/releases/tag/1.0.4)
7. **Failure recovery.** Prefer resumable tools and explicit recovery instructions over repeating the same failing network operation. A failed connection is not evidence that the user's displayed server state is wrong; report the observed endpoint state precisely.

## Suggested engineering slices

- **P0: capability model.** Represent kaiHEN/loader-only/held-RPC/FS→kaiHEN states and gate tools by their actual contracts.
- **P0: trusted-tool manifest.** Add Checkpoint, KaiDump (unendorsed) and the FTPD plugin with source, revision, hash, install method and validation status.
- **P0: NRO delivery.** Add nxlink delivery with release-hash verification and clear install-vs-launch behavior.
- **P1: robust SD export.** Support the FTPD plugin and large-file transfer tests; retain OunceShell only where its behavior is proven.
- **P1: current CivSwitch documentation.** Document semi-untethered RPC removal and the v0.8.2/v0.9.1 OunceCake UI difference.
- **P1: archive workflow.** Add NUP verify/reveal actions and keep save exports, dump outputs and partial files distinct.
- **P2: native cloud uploader.** Continue from the self-contained design repository rather than expanding Checkpoint beyond its validated scope.

These slices are proposals, not commitments or completed implementation. Current Drive upload work was stopped before completion; no successful cloud upload is claimed.
