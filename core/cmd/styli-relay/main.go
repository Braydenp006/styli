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

	"golang.org/x/oauth2/google"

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
	fcmCreds := flag.String("fcm-credentials", os.Getenv("FCM_CREDENTIALS_PATH"), "path to the Firebase service account JSON")
	tlsCert := flag.String("tls-cert", os.Getenv("RELAY_TLS_CERT"), "TLS certificate file")
	tlsKey := flag.String("tls-key", os.Getenv("RELAY_TLS_KEY"), "TLS key file")
	plain := flag.Bool("plain", false, "serve plain HTTP, only behind a proxy that adds TLS")
	flag.Parse()
	secret := os.Getenv("RELAY_SECRET") // from the environment only, so it never shows in the process list
	if len(secret) < 32 {
		log.Fatal("styli-relay: set RELAY_SECRET (at least 32 characters); atriums send it as STYLI_PUSH_RELAY_SECRET")
	}
	if !*plain && (*tlsCert == "" || *tlsKey == "") {
		log.Fatal("styli-relay: give -tls-cert and -tls-key, or -plain behind a TLS proxy")
	}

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
	if *fcmProject != "" && *fcmCreds != "" {
		b, err := os.ReadFile(*fcmCreds)
		if err != nil {
			log.Fatalf("styli-relay: read FCM credentials: %v", err)
		}
		creds, err := google.CredentialsFromJSON(context.Background(), b, "https://www.googleapis.com/auth/firebase.messaging")
		if err != nil {
			log.Fatalf("styli-relay: FCM credentials: %v", err)
		}
		ms.FCM = pushrelay.NewFCMSender(pushrelay.FCMConfig{
			ProjectID: *fcmProject,
			TokenFunc: func(context.Context) (string, error) { // the token source caches and renews before expiry
				t, err := creds.TokenSource.Token()
				if err != nil {
					return "", err
				}
				return t.AccessToken, nil
			},
		})
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           &pushrelay.Handler{Sender: ms, Secret: secret},
		ReadHeaderTimeout: 5 * time.Second,
		// Without these an idle or slow client holds its connection forever.
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("styli-relay: listening on %s", *addr)
	if *plain {
		log.Fatal(srv.ListenAndServe())
	}
	log.Fatal(srv.ListenAndServeTLS(*tlsCert, *tlsKey))
}
