package v3

// contentNow says what a file all have signed holds now, "" while they haven't.
// SIGNED is what they signed, by its content: kept as it was written
// (signed_sha256), so the signed version restored is the signed file again.
// CHANGED is anything else: the lock lifted since, the file was given a new
// version or lost the signed one. Its request stays as it ended, and no screen
// says of it that it is signed.
//
// One signed before that was kept holds the PDF its signers were sent only
// where the signed one is gone. Of any other it isn't known, which is said as
// it is: UNKNOWN.
func (asked *signatureRequest) contentNow(item *file) string {
	switch {
	case asked.status != "COMPLETED":
		return ""
	case asked.signedContent != "" && item.SHA256.String == asked.signedContent:
		return "SIGNED"
	case asked.signedContent != "" || item.HeadRevision.String == asked.revision:
		return "CHANGED"
	}
	return "UNKNOWN"
}
