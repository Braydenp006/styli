# Privacy policy

Last updated 23 December 2026.

Styli is a notes app that keeps your notes on your own devices. This policy covers the Styli apps for phones and tablets, the desktop app, and the atrium and its web pages.

## The short version

Styli collects nothing about you. There are no accounts, no analytics, no advertising and no tracking. Your notes, recordings and settings stay on your devices and on your atrium, a computer that you run yourself. The developer of Styli never receives them.

## Where your notes go

Your notes, handwriting, attached files, recordings, transcripts and settings are kept on the device you made them on. When you pair a device with your atrium, they are copied between your paired devices and the atrium, over your own network or a VPN that you set up. These connections are encrypted, and only devices you have paired yourself can take part.

Nothing is sent to the developer of Styli or to any cloud service run by Styli.

## The AI reader

Styli can turn handwriting and diagrams into text, fill out recording notes, suggest paths and find related notes with an AI model. Notes are sent only to the AI server whose address you enter in Settings, which is usually a program running on your own atrium or computer. If you enter the address of a service run by someone else, the notes you ask it to read are sent to that service, and its own privacy policy applies. Styli asks you once before it sends notes to an address outside your own network.

You can also run a small AI model on the phone or tablet itself. It is downloaded once, when you choose Download in Settings, from Hugging Face (huggingface.co), where the model's makers publish it. The download sends nothing of yours, but Hugging Face sees the address it came from, under its own privacy policy. After that the model works with no connection, and the notes it reads never leave the device.

## Recordings (Audire)

The microphone is used only while you are recording, after you tap Record. Recordings are turned into text on the device that recorded them: on iPhone and iPad with Apple's speech recognition, set to work on the device only; on other phones and tablets and on computers with a speech model that runs on the device. The audio is never sent anywhere to be transcribed. It is kept with its note, and syncs to your atrium like the rest of the note.

Where Styli uses its own speech model, it is downloaded once, when you choose Download in Audire's settings, from Hugging Face (huggingface.co), where the whisper.cpp project publishes it. The download sends nothing of yours, but Hugging Face sees the address it came from, under its own privacy policy. You can choose a model file you already have instead.

## The time check

Before the atrium's cleanup deletes old trash or old versions, it can ask a time server whether the atrium's clock is right. This check is off until you turn it on. When it is on, the atrium asks the time server you choose (pool.ntp.org unless you change it) for the time. The request contains none of your notes, but the time server sees the address it came from. You can point it at your own router instead, or leave it off.

## The update check

At most once every 12 hours, Styli asks whether a newer version is out, so it can tell you about it: on iPhone and iPad it asks the App Store's public lookup, and on other phones and tablets, and in the desktop app, GitHub's public list of Styli releases. The request names only the app, not you, and contains none of your notes. Apple or GitHub sees the address it came from, under its own privacy policy. The desktop app downloads a new version from GitHub only when you press Update Now, and you can turn its check off in Settings, Desktop app. The styli server program never checks by itself.

## Permissions

The apps ask only for what a feature needs:

- Storage (on some phones and tablets): to keep your notes in the folder you choose.
- Network and local network: to find your atrium on your network and sync with it.
- Microphone, and on some phones and tablets a notice while recording: to record in Audire.
- Speech recognition (iPhone and iPad): to transcribe recordings on the device.
- Camera (iPhone and iPad): to put a photo on a page when you choose Add, then Camera.
- Notifications (on some phones and tablets): to show that a recording or a sync is running.

## The app stores

If you install Styli from an app store, the store handles the download under its own privacy policy. If you have allowed it in your device's settings, the store may share crash reports and basic usage figures with the developer. These come from the store, not from Styli, and contain no notes.

## Crash reports

If Styli closes unexpectedly, it can offer to send a crash report the next time it opens. Nothing is sent unless you tap Send Crash Report, and the report opens in a new email first, so you can read it before it goes. It holds what went wrong in the app's code, your device model, its system version and the Styli version. It never holds your notes.

## Children

Styli is not aimed at children, and it collects no information from anyone.

## Your choices

As the developer holds nothing about you, there is nothing to ask for, correct or delete. Your notes are yours: you can export them, move them or delete them at any time, and removing the app and your atrium removes everything.

## Changes

If this policy changes, the new version appears in the app, with its date at the top.

## Contact

Questions about privacy: brayden@styli.ink
