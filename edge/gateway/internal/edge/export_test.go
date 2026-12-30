package edge

func GatedProcedures() []string {
	out := make([]string, 0, len(adminProcedures))
	for procedure := range adminProcedures {
		out = append(out, procedure)
	}
	return out
}
