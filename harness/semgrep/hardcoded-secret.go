package fixtures

import "os"

func secretFixtures() {
	// ruleid: hardcoded-secret
	apiKey := "fixture-not-a-real-key"
	// ruleid: hardcoded-secret
	var dbPassword = "correct-horse-battery"
	// ok: hardcoded-secret
	token := os.Getenv("RUBREL_TOKEN")
	// ok: hardcoded-secret
	passwordLabel := "pw"
	_, _, _, _ = apiKey, dbPassword, token, passwordLabel
}
