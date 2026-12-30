package install

import "io/fs"

// The only candidate is a pre-existing bin directory under USERPROFILE.
// Creation still uses the exclusive, no-links path in the transaction.
func privateDir(info fs.FileInfo) bool { return info.Mode().Perm()&0200 != 0 }
