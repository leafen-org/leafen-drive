package store

// setupGuide is how far a person's setup of the drive is — the steps they did
// and those they closed, and how the guide to them is shown —, as JSON: kept
// with the account, so it is the same on every computer the person signs in
// on, and no one else's in the same browser.
const setupGuide = `ALTER TABLE user_settings ADD COLUMN setup TEXT NOT NULL DEFAULT '';`
