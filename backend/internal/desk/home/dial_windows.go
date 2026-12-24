package home

// checkOwner: on Windows the data folder and the temporary folder are both in
// the person's own profile, and the standard library can't read a file's owner.
func checkOwner(string) error { return nil }
