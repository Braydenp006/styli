# Phone and device notifications: plan (agreed 2026-12-15; local built the same day, cloud half built and hidden)

**Built 2026-12-15 (local):** `GET /sync/v1/activity` (`syncsrv/activity.go`), `mobile.NewEvents` (`core/mobile/notify.go`, needs no vault so it runs with the app closed), Android's 15-minute JobScheduler check and Settings, Notifications (`Notifications.kt`), the iPhone's background refresh, check on opening and the same screen (`Notifications.swift`, not yet compiled). The web UI's "Phone notifications…" placeholder is gone. **Not built:** cloud (the relay, its Apple and Google keys, and where it runs; the screens show it as not available yet) and the desktop's system notification (step 5).

**Built 2026-12-15 (desktop, step 5):** the desktop app's system notification from its background check (`core/internal/notify`, which the phones' `mobile.NewEvents` now uses too).

**Cloud (step 7), half built and hidden:** the relay (`cmd/styli-relay`: TLS or `-plain` behind a TLS proxy, a shared `RELAY_SECRET` of 32 characters or more, Apple's key signed with `golang-jwt`, Google's credentials from a service account file, renewed by `x/oauth2`) and the atrium's side (`POST /sync/v1/push`, `internal/push`: wakes only trusted devices, needs `STYLI_PUSH_RELAY` as an https address and `STYLI_PUSH_RELAY_SECRET`). Not built: the phones never get a push token (no Firebase on Android, no `registerForRemoteNotifications` on the iPhone), so the "How it's sent" choice is hidden (`Notify.CLOUD_READY`, `Notify.cloudReady`) and every device uses local.

Once agreed, the decisions move into `DESIGN.md` (Notifications) and this file goes.

## What the design says today

Every event goes to the atrium's activity feed. Phone notifications are optional, chosen per event type, and "pass through Apple's or Google's push services, so notification content stays minimal". That was written when the iPhone had only the web app. It now has its own app, which changes the options.

## The problem with real push

A push that wakes a phone needs Apple's APNs or Google's FCM, and both need a sender that holds a key:

- **APNs** needs a key from an Apple developer account, kept on a server. Each person self-hosting would need their own developer account, or there is a central Styli relay holding the key. A central relay is a third-party cloud service, which the design rules out.
- **FCM** needs a Firebase project, with the same problem, and on Android pulls Google Play services into the app.
- **UnifiedPush / ntfy** (Android only) can be self-hosted, so it fits the rules, but needs a second app (the distributor) on the phone.

## The options

| Option | How | Fits "no third-party cloud" | Reliability |
| --- | --- | --- | --- |
| A. Local notifications from sync (recommended first) | Each device already talks to the atrium. When it syncs, it asks for new events and shows them itself. Android: periodic work (WorkManager, about every 15 minutes at best) plus every foreground sync. iPhone: on each sync while open and Background App Refresh when iOS allows it. Desktop: on each background sync. | Yes: nothing leaves your network. | Good on Android and desktop. Late or missing on the iPhone when the app has not run for a while: iOS decides when refresh runs. |
| B. Android self-hosted push (not planned now) | The atrium sends to a UnifiedPush distributor (for example ntfy, self-hosted) that wakes the app. | Yes, if the distributor is self-hosted. | Near instant. Extra setup and an extra app. |
| C. APNs / FCM through a relay | A Styli relay holds the keys. | No. | Instant on both. |

**Decided 2026-12-15:** both A and C, as a choice per device in Settings, Notifications, "How it's sent". Local (A) is the default; cloud (C) is an opt-in. B is left out for now.

### Settings, Notifications, "How it's sent"

Two options, each with its trade-offs written under it:

**Local (default).** Your device checks the atrium itself when it syncs and shows the notification.
- Nothing goes through Apple, Google or anyone else; works with no internet, only your own network.
- No account or extra setup.
- Can be late: on Android about every 15 minutes, on the iPhone only while Styli is open or when iOS lets it refresh in the background (hours apart, never after you swipe it away).

**Cloud.** The atrium sends a wake-up through Apple's (iPhone) or Google's (Android) push service, and the device then fetches what happened from the atrium and shows it.
- Arrives within seconds, even with the app closed, on the iPhone too.
- The wake-up carries no text and no note content: the words of the notification come from your atrium over the paired connection, as in local. Apple or Google only learn that your device was woken, and when.
- The atrium needs an internet connection, and it only works while the push relay and Apple's or Google's service are up.
- On Android it needs Google Play services (not on de-Googled phones).

**Tapping cloud** shows these points once more and asks to confirm, as with the app backup switch.

### What changes with the choice

- The per-kind switches below are the same in both modes. In local mode a line under them says when this device checks ("Checked about every 15 minutes" on Android, "Checked when Styli is open or refreshing" on the iPhone); in cloud mode it says "Sent as it happens".
- If cloud can't be reached (no internet, relay down), the device falls back to local checks by itself and says so on the Notifications screen.

### The relay: needs your decision

Apple only accepts pushes signed with a key from the developer account that publishes the app. So the cloud option needs a small relay that holds that key: the atrium sends it "wake device X", it signs and passes it to Apple or Google. Who runs it:

1. **A Styli relay, run by whoever publishes the app.** Works for everyone with no setup. It is a third-party cloud service, which `DESIGN.md` rules out ("No third-party cloud", line 13), so that rule would change to "no third-party cloud for notes; an opt-in wake-up relay for notifications".
2. **Your own developer account.** Fine while you build the iPhone app yourself, impossible for anyone installing a published app.

I suggest 1, with the rule reworded as above, since the relay never sees a note, a name or any text. It needs your agreement because it changes a core rule.

## How A works

1. **A new sync endpoint** `GET /sync/v1/activity?since=<time>`: the same feed as `/api/activity`, behind the paired, mutual-TLS connection like every other `/sync/v1` call. It gives kind, time and the short text only. The activity feed already holds no note text ("Nothing here holds the text of your notes"), so nothing new is exposed.
2. **What each device keeps:** the time of the newest event it has shown, in its own settings (not synced), so each device shows each event once. A new device starts at "now", so it does not show old events.
3. **Which events (both modes):** a per-device choice in Settings, Notifications, one switch per kind. Defaults:

   | Kind | Default |
   | --- | --- |
   | Conflict (a note needs settling) | On |
   | Failed change | On |
   | A pairing request is waiting on the atrium | On |
   | Atrium warnings (backup reminder, rollback, storage) | On |
   | A device changed the AI's address | On |
   | AI reading finished | Off |
   | Cleanup, zombie files | Off |

4. **Grouping:** several events of one kind since the last look become one notification ("3 notes need settling"), so a long offline spell does not bring a flood.
5. **Tapping one** opens the matching screen: conflicts, the device list, Settings, Atrium.
6. **The atrium itself** shows nothing through this; its own window or screen has the feed and the toasts already.

## Where it is built

| # | Step | Who |
| --- | --- | --- |
| 1 | `/sync/v1/activity` with `since`, and its tests (unpaired refused, `since` honoured, no note text) | Opus (sync connection) |
| 2 | `core/mobile` `NewEventsJSON(since)`, used by Android and the iPhone | Opus |
| 3 | Android: Settings, Notifications; WorkManager check; the notification channel per kind | Worker, with briefs |
| 4 | iPhone: the same screen; check on sync and on Background App Refresh | Worker, compiled through CI |
| 5 | Desktop: a system notification from the background sync | Worker |
| 6 | "How it's sent" choice with the confirm step, and falling back to local | Worker, after 1 to 5 |
| 7 | Cloud: the relay, the atrium sending wake-ups, devices registering for push (once the relay question is answered) | Opus (keys, a service outside the network) |

## Questions

Answered 2026-12-15: a Styli relay, with the rule reworded (done in `DESIGN.md`); the default switches as in the table; the web button removed. The kinds follow the feed's own: conflict, failed and rollback on; device, AI, zombie and cleanup off. A pairing request has no kind of its own yet.

### The web UI's "Phone notifications…" button

It has no job left: the choice lives in each app's Settings, and browser access is going away in the long run. Keeping it "for when push is off" doesn't add anything either, because the atrium's Activity tab and its toasts already are what you look at when no notification arrives. I suggest removing it when the apps get their Notifications screen.
