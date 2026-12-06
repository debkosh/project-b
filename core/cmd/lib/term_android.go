package main

// quitWhenAskedToEnd does nothing on Android, whose app has no quit of its own: the system
// ends it, and says why (ExitReason).
func quitWhenAskedToEnd() {}
