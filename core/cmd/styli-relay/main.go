// Command styli-relay is the minimal wake-up push relay for Styli's opt-in
// Cloud notifications (docs/NOTIFICATIONS.md). It holds APNs/FCM keys and
// forwards empty wake-up pushes; it never receives note text or user data.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"styli/core/internal/pushrelay"
)

func main() {
	addr := flag.String("addr", ":8090", "listen address")
	apnsKey := flag.String("apns-key", os.Getenv("APNS_KEY_PATH"), "path to APNs .p8 key file")
	apnsKeyID := flag.String("apns-key-id", os.Getenv("APNS_KEY_ID"), "APNs Key ID")
	apnsTeamID := flag.String("apns-team-id", os.Getenv("APNS_TEAM_ID"), "APNs Team ID")
	apnsBundle := flag.String("apns-bundle", os.Getenv("APNS_BUNDLE_ID"), "iOS bundle ID")
	apnsSandbox := flag.Bool("apns-sandbox", os.Getenv("APNS_SANDBOX") == "1", "use APNs sandbox")
	fcmProject := flag.String("fcm-project", os.Getenv("FCM_PROJECT_ID"), "Firebase project ID")
	fcmToken := flag.String("fcm-token", os.Getenv("FCM_BEARER_TOKEN"), "static FCM bearer token (or supply via wrapper)")
	flag.Parse()

	ms := &pushrelay.MultiSender{}
	if *apnsKey != "" {
		pemBytes, err := os.ReadFile(*apnsKey)
		if err != nil {
			log.Fatalf("styli-relay: read APNs key: %v", err)
		}
		s, err := pushrelay.NewAPNsSender(pushrelay.APNsConfig{
			KeyPEM: pemBytes, KeyID: *apnsKeyID, TeamID: *apnsTeamID, BundleID: *apnsBundle, Sandbox: *apnsSandbox,
		})
		if err != nil {
			log.Fatalf("styli-relay: %v", err)
		}
		ms.APNs = s
	}
	if *fcmProject != "" && *fcmToken != "" {
		tok := *fcmToken
		ms.FCM = pushrelay.NewFCMSender(pushrelay.FCMConfig{
			ProjectID: *fcmProject,
			TokenFunc: func(context.Context) (string, error) { return tok, nil },
		})
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           &pushrelay.Handler{Sender: ms},
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("styli-relay: listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
