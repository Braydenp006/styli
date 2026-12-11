package vault

// FreeSpace is how many bytes the disk holding the vault has free for it. ok
// is false where that can't be told; nothing is limited then.
func (v *Vault) FreeSpace() (free int64, ok bool) { return freeSpace(v.root) }
