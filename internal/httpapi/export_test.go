package httpapi

// SetDraftBatchChars lets tests force a transcript draft into several
// batches. It returns a function restoring the previous size.
func SetDraftBatchChars(n int) func() {
	old := draftBatchChars
	draftBatchChars = n
	return func() { draftBatchChars = old }
}
