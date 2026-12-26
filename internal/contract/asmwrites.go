package contract

import "fmt"

// validateAsmWrites checks what can be seen without the sources (CP 9.14a). Whether
// the function exists and has these pointers is read from the program that the
// prover gets (internal/gates/asmframe.go), and whether it writes no more than this
// from a run on the machine.
func (m *Manifest) validateAsmWrites() error {
	if len(m.AsmWrites) == 0 {
		return nil
	}
	if m.Mode == ModeAdopted || m.Triage == "foreign_quarantine" {
		return fmt.Errorf("asm_writes: adopted and quarantined code has no proofs that could use it; remove the key")
	}
	if !m.HasAsmSources() {
		return fmt.Errorf("asm_writes: the slice has no assembly among its sources; remove the key")
	}
	for _, name := range m.AsmWrites.Names() {
		frame := m.AsmWrites[name]
		if !isCIdentifier(name) {
			return fmt.Errorf("asm_writes: %q is not a C identifier", name)
		}
		if len(frame) == 0 {
			return fmt.Errorf("asm_writes: %s has no pointer; name each one that it writes through, or remove the entry", name)
		}
		for _, p := range frame.Pointers() {
			if !isCIdentifier(p) {
				return fmt.Errorf("asm_writes: %s: %q is not a C identifier", name, p)
			}
		}
		if err := frame.Check(); err != nil {
			return fmt.Errorf("asm_writes: %s: %w", name, err)
		}
	}
	return nil
}
