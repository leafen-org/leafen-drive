package store

// vaultReceived keeps when a version put aside for the vault came to the
// server (v3/vault_upkeep.go), beside the time its client gives it. Of those
// put aside before, the time they have is all there is.
const vaultReceived = `
ALTER TABLE vault_revisions ADD COLUMN received_time TEXT NOT NULL DEFAULT '';
UPDATE vault_revisions SET received_time = modified_time;
`
