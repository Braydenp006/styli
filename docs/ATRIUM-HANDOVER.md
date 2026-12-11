# Atrium handover and rebuild: plan (agreed 2026-12-10)

Recovery (steps 1 to 3) is built; handover and the screens are not. Once all of it is built, the decisions move into `DESIGN.md` (Changing or replacing the atrium) and this file goes. All of it is Opus work: it moves the only full copy of the notes and changes which key every device trusts.

## The two cases

- **Handover:** the old atrium is alive. It copies everything to the new one, then signs a statement that the new key is the atrium now. Devices follow by themselves.
- **Recovery:** the old atrium is dead. A new atrium starts from whatever there is (a backup, a device's folder, or nothing). Nobody can sign for it, so you confirm it once on one trusted device, and each other device asks for one tap before it follows.

The design lists four recovery options. I propose **one mechanism for all four**: they differ only in the folder the new atrium starts from, and most of the work is already built (see below).

## What is already built

- **A restored atrium is detected** (new epoch) and every device then compares everything it holds with the atrium's list. A note the atrium lacks is pushed again; a note that differs is merged, never pulled over the device's copy (doubted bases). Nothing a device holds is lost to a restore.
- **Ink merges by stroke ID, text three-way, or kept and flagged with no shared version.**
- **`.ids/` travels with the vault:** devices, trusted browsers, settings, history, trash, itineraria.

What is missing is the part about keys: today a device talks only to the atrium key it saved at pairing, and devices do not know each other's keys, so every one of these cases would end in "pair everything again".

**New, needed by both cases: devices know the device list.** The atrium sends each device the list of paired devices (name, key ID, public key, revoked or not) with every sync, and the device keeps the latest copy in its config folder. Revoked devices are marked, so a revoked device can never confirm a new atrium.

## Handover

1. **Pair the new machine as a device** (as today). That gives an authenticated connection between the two, with nothing new to secure. (Decided 2026-12-10.) **Or copy it yourself:** for someone who prefers it, the new machine can start from a copy of the vault made by hand (USB, rsync); it still pairs as a device first, and step 3 then only checks the copy against the old atrium's list and fetches what differs.
2. **Settings, Atrium, Change atrium, pick it.** The old atrium freezes: it refuses pushes ("The atrium is moving, try again soon"; devices keep working offline), the web UI turns read-only, the AI queue and the maid pause.
3. **The new machine copies the whole vault** over the sync connection: notes, ink, files and `.ids/`, plus the parts outside the vault that would otherwise be lost: `ai.db` (without it, every re-conversion writes a conflict copy) and the atrium's counter copy (without it, the new atrium picks a new epoch and every device does a full check). Then it checks every file against the old atrium's list of hashes.
4. **The old atrium signs the handover** with its own key (Ed25519, the standard library): old key, new key, new addresses, epoch, counter, time. The new machine stops being a device and starts as the atrium with that vault. Its own device files (bases, cursor) are moved aside, not deleted.
5. **Devices follow.** A device that reaches the old atrium gets the statement instead of a sync; it checks the signature against the key it already trusts, saves the new key and addresses, and syncs with the new atrium. Same epoch and counter, so nothing is re-sent. The new atrium shows the statement too, so a device that was away and finds only the new one (its advert carries a different key) can still follow. That is the one new hole in the pinning: a device may open a connection to an unknown key, but only to fetch the statement, and sends nothing before the signature checks out.
6. **The old atrium stays in "moved" mode** until you stop it, and lists which devices have followed. Its vault is kept as it was; you delete it when you choose.

## Recovery (old atrium dead)

1. **Start the new atrium in recovery mode** (`styli serve --recover`, or "My atrium is gone" in setup) on one of: a restored backup, a device's own folder (best if it was on Full sync), or an empty folder (rebuild from all devices). It gets a new key and a new epoch. A device folder has its device-only files moved aside first.
2. **Confirm it once, on one trusted device** (decided 2026-12-10, replacing "each device pairs again"). The new atrium shows magic words; you type them on any one device that is not revoked and compare the emoji, as in pairing today. That device then signs a statement with its own key: the new atrium's key and addresses, the epoch, the time. If the new atrium started from a device's folder, that device can be the one that confirms.
3. **Every other device asks for one tap.** It finds the new atrium (advert, or an address it knows), fetches the statement, checks the signature against its saved device list, and shows: "Your atrium moved to *name*, confirmed by *Tablet* on *date*. Follow it?" It sends nothing until you tap. Why the tap stays: without it, one stolen, unlocked device could draw every other device's notes to an atrium the thief runs. With it, the thief gets only the device they hold. On the atrium side, recovery mode lets a key from the device list connect again (today a known key is refused at pairing), keeping its name in the list. On the device, following keeps its vault and its sync state; only the saved atrium key and addresses change.
4. **The existing restore logic does the rest:** new epoch, full check, every note the atrium lacks is pushed, every difference merged. Cached copies count, as they are on the device.
5. **The recovery report** on the dashboard: each device also sends the IDs and names of notes it knows of but does not hold (online-only, cleared). Any that no device sent, once you say every device is back, are listed as lost.

What recovery cannot bring back without a backup: history, trash, itineraria, the AI's past output (so the first re-conversion of a notebook writes a conflict copy beside your edits), trusted browsers (when not starting from a backup).

## Not in the first version

- Handover to an Android atrium (its own plan says so).
- Keeping the web CA: the new atrium has a new key, so a new `styli-<id>.local` name and a new CA. The iPhone installs the CA again and signs in again.
- Noticing that a "dead" atrium came back. Devices follow the new key and ignore its adverts; edits made in its web UI after recovery go nowhere. Setup says to stop the old one for good.

## Steps

| # | Step | Model |
| --- | --- | --- |
| 1 | Check that a note pushed again after a restore keeps its ID (itineraria and links to it depend on that) | Opus |
| 2 | Device list on devices: the atrium sends it, the device keeps it. Then recovery mode: start from a folder with a new key, set device files aside, confirm on one device, the signed statement, one tap on the others, keep the device's vault when it follows. Tests: offline devices, two devices with diverged copies, an empty start, a device on online-only, a forged statement, a statement from a revoked device | Opus |
| 3 | Recovery report | Opus, screens by brief |
| 4 | Handover: freeze, copy with check, signed statement, devices follow. Tests: a device offline through the whole handover, a copy cut halfway, a forged statement, a device that only finds the new atrium | Opus |
| 5 | Screens: Change atrium, My atrium is gone, the follow list | Brief |
| 6 | Try both with your machines and the tablet, on sample notes | You |

Steps 1 to 3 are built (2026-12-11): `core/internal/recovery` and the commands `styli serve --recover`, `styli join --confirm-atrium` and `styli follow`; the web API (`/api/sync/recovery`, `/api/sync/moved`, `/api/sync/follow`) and the tablet core (`MovedAtrium`, `FollowMovedAtrium`, `ConfirmAtrium`) are ready for the screens. Tests: `syncdev/recovery_test.go`, `pairing/recovery_test.go`. Two things settled while building it:

- A new atrium records the devices' versions as the ones to keep, so devices do not take it for a rollback and nothing waits for a choice.
- A device paired after the confirming device last synced is not in its list, so the new atrium refuses it and it pairs again.

Recovery first: it is smaller, reuses most of what exists, and is the case that matters if the atrium dies before phase 6 ends.

## Decided (2026-12-10)

1. One mechanism for all four recovery options; only the starting folder differs.
2. Handover: the new machine pairs as a device first and copies over that connection; copying the vault by hand is offered too.
3. A handover brings the paired devices with it: a device that finds only the new atrium may connect to its unknown key, only to fetch the old atrium's signed statement, and sends nothing before the signature checks out.
4. Recovery: confirmed once, with words and emoji, on one trusted device; every other device follows after one tap. Devices keep the device list so they can check that confirmation.
