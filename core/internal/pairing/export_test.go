package pairing

// ForTest moves the open session to Vouching for the device, as if the words
// and the emoji had been checked on both sides.
func ForTest(a *Atrium, deviceID, name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.s.phase, a.s.deviceID, a.s.name, a.s.atrium, a.s.device = Vouching, deviceID, name, true, true
}
