# The Android app on Google Play (internal testing)

Every push to main that changes the Android app builds a release bundle on GitHub and uploads it to Play's internal
testing track (`.github/workflows/play.yml`). Play then updates the app on the tablet by itself, like TestFlight does for
the iPhone app. Until the secrets below are set, the workflow skips its steps and stays green.

Play App Signing is on: the key in this repo's secrets is only the **upload key**. Google re-signs the app with its own
key before it reaches a phone. If the upload key is ever lost, Play support can reset it; the app itself is never lost.

## 1. Make the upload key (once, on your own computer)

```sh
keytool -genkeypair -v -storetype PKCS12 -keystore styli-upload.jks -alias upload \
  -keyalg RSA -keysize 4096 -validity 10000
```

It asks for a password (PKCS12 uses the same one for the store and the key) and a name, which can be just yours. Keep
`styli-upload.jks` and its password somewhere safe outside the repo (`*.jks` is in `.gitignore`).

## 2. Add the signing secrets to GitHub

They go in the repo's `stores` environment, which only `main` may use: Settings, Environments, New environment, `stores`,
then Deployment branches and tags, Selected branches and tags, and add `main`. Leave Required reviewers off, or every
build waits for you. Then, with the GitHub CLI, from the folder that holds the key. The password ones ask you to type the value, so it never lands
in your shell history:

```sh
base64 -w0 styli-upload.jks | gh secret set STYLI_UPLOAD_KEYSTORE_B64 --env stores -R braydenp006/styli
gh secret set STYLI_UPLOAD_STORE_PASSWORD --env stores -R braydenp006/styli   # the keystore password
gh secret set STYLI_UPLOAD_KEY_PASSWORD --env stores -R braydenp006/styli     # the same password again
gh secret set STYLI_UPLOAD_KEY_ALIAS --env stores -R braydenp006/styli --body upload
```

(Or on github.com: the repo's Settings, Environments, stores, Add environment secret, with the same names. For
the keystore, paste the output of `base64 -w0 styli-upload.jks`.)

From now on the Play workflow builds a signed bundle on each push to main and keeps it as a download on the run's page.

## 3. Set up the app in Play Console (once Google has verified you)

1. **Create the app:** All apps, Create app. Name Styli, App, Free. The package name is fixed by the first upload and
   must be `app.styli.ink`.
2. **Testers:** Test and release, Testing, Internal testing, Testers tab. Make an email list with your own Google account
   and save. Copy the opt-in link, open it on the tablet and accept.
3. **First release, by hand** (Play only takes the very first upload through the website):
   - On GitHub: Actions, Play, Run workflow (on main). When it finishes, download `Styli-aab-N` from the run's page and
     unzip it to get `app-release.aab`.
   - In Play Console: Internal testing, Create new release. When it asks about app signing, keep **Use a Google-generated
     key** (that is Play App Signing). Upload `app-release.aab`, save, review and start the rollout.
   - Play may first ask you to fill in a few app details or declarations (for example the microphone and foreground
     service permissions the app uses; Styli no longer asks for All files access). The dashboard lists what's missing.
4. **A service account for GitHub:**
   - In Google Cloud Console (console.cloud.google.com): make a project (any name), search for **Google Play Android
     Developer API** and enable it.
   - IAM and admin, Service accounts, Create service account (any name, no roles needed). Open it, Keys, Add key, Create
     new key, JSON. A `.json` file downloads.
   - Back in Play Console: Users and permissions, Invite new users. Paste the service account's email (ends in
     `.iam.gserviceaccount.com`). Under App permissions add Styli, and tick **Release apps to testing tracks** (and **Manage store presence** if you want CI to sync the Play Store listing text and Feature Graphic automatically via `android/tools/play_sync.py`). Invite.
   - Add the key to GitHub, then delete the downloaded file:
     ```sh
     gh secret set PLAY_SERVICE_ACCOUNT_JSON --env stores -R braydenp006/styli < the-key-file.json
     ```

From here on every push to main that changes the Android app reaches the tablet through Play with nothing done by hand.
Each upload's version code is the Play workflow's run number. Turn on auto-update for Styli in the Play Store app if it
isn't on already.

## Switching the tablet to the Play build

The Play build is signed with Google's key, so it won't install over a build you installed yourself (debug, or the local
release build signed with the debug key). Uninstall that first: Styli's own folder goes with it, so let it bring the copy
of your notes up to date first (it does each time you leave the app), or check the copy folder in Settings, Storage. After
installing from Play, choose that copy folder when Styli asks after the tour (or in Settings, Storage) and the notes are brought back in.
