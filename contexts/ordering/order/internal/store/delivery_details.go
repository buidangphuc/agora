package store

func (a Address) Erased() bool {
	return a.Province == 0 && a.WardCode == "" && a.Street == erasedMask
}
