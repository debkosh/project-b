//go:build extensions

package flags

// On a phone extensions are off until the person turns them on, in Settings' Extensions.
func init() {
	for i := range All {
		if All[i].ID == Extensions {
			All[i].Default = ""
		}
	}
}
