# Releasing Styli for desktops and servers

How a new version of the desktop app and the `styli` server gets to people, and how they know it is yours. The phone and tablet apps go through their stores and are not part of this.

## How it is kept safe

- Every release is a list of files (version, name, size, SHA-256) **signed on your own computer**. The private key is never on GitHub, so someone who takes over the repository or its releases still can't get anything installed.
- The apps have the public keys built in (`core/internal/update/release-keys.txt`). They check the signature first, then the size and hash, before they open anything.
- They refuse a version that isn't newer, and a list older than one they have already seen.
- Checking is by itself, twice a day at most. Installing never is: someone presses Update Now, or runs `styli update`.
- If the new app doesn't open the notes within two minutes, the old one is put back and opened, and that version isn't offered again by itself.

What it doesn't protect from: a build that was already bad when you signed it. Look at what `publish.sh` shows you before you type the version.

## Once: your keys

You need `gh` (signed in, and new enough to have `gh attestation verify --source-digest`), `jq` and `ssh-keygen` on your computer.

1. Make the release key, and give it a passphrase when asked:

   ```
   mkdir -p -m 700 ~/.config/styli-release
   ssh-keygen -t ed25519 -f ~/.config/styli-release/key -C "styli release"
   ```

2. Make a spare the same way, in case the first is lost or stolen. Keep `spare` on a USB stick in a drawer, and delete it from the computer once it is copied:

   ```
   ssh-keygen -t ed25519 -f ~/.config/styli-release/spare -C "styli release spare"
   ```

   With a security key, `-t ed25519-sk` works too.

3. Put both public lines in the app, and commit that:

   ```
   cat ~/.config/styli-release/key.pub ~/.config/styli-release/spare.pub >> core/internal/update/release-keys.txt
   ```

4. On GitHub, in the repository's Settings, Environments: make one called `release`, tick **Required reviewers**, and add yourself. Under **Deployment branches and tags**, allow only tags that match `v*`.

Until step 3 is in a build, that build says it doesn't update itself. So the first version with your keys is installed by hand, and every one after it can be an update.

## Each release

1. Push the version's tag, from main:

   ```
   git tag v0.2.1 && git push origin v0.2.1
   ```

2. GitHub builds everything (about 15 minutes), then asks you to approve the `release` environment. That makes a **draft** nobody else sees.

3. Sign and publish it from your computer:

   ```
   tools/release/publish.sh 0.2.1
   ```

   It downloads the draft, measures each file against the list, checks GitHub's build proof that the release workflow made each one from the commit your own tag names, shows you what will be signed, and asks you to type the version. Then it asks for your key's passphrase.

Update your atrium before your other computers. A computer won't take an update that syncs in a newer way until the atrium has it.

## Servers

`styli update --check` says whether there is a newer version. `styli update` installs it: it keeps the old program beside the new one, and puts it back if the new one doesn't run. Run it as whoever owns the program file (usually root). On Windows it also restarts the Styli service; elsewhere, restart it yourself:

- Linux: `systemctl restart styli`
- FreeBSD: `service styli restart`

## If something goes wrong

- **A bad version is out.** Publish a newer one. The apps never go back to an older version, so taking the release down only stops new installs.
- **The key is lost or stolen.** Sign with the spare: `STYLI_RELEASE_KEY=/path/to/spare tools/release/publish.sh 0.2.2`. In that version, take the old line out of `release-keys.txt` and add a new spare.

## Not signed by Apple or Microsoft yet

- **macOS:** the first download has to be allowed in System Settings, Privacy & Security. Your Apple developer membership covers a Developer ID certificate, which would remove that, but making one and trying it needs a Mac.
- **Windows:** SmartScreen warns on the first download (More info, Run anyway). A certificate that stops it costs money every year.

Why the releases are marked as prereleases, with a separate one called `desktop`: the Android app reads GitHub's "latest" release as news of its own version, so a desktop release must not become that.
