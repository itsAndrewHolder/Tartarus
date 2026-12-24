// Package core embeds the core slices the doctor probe doc-spill (CP 7.19)
// builds its spill round trip from, so the probe runs in an image that does
// not ship those slices' trees; go:embed cannot reach core/ from internal/.
package core

import "embed"

// SpillProbeFS holds the sources, headers and manifests of t_u64, t_f64,
// t_os, t_page, t_atomic, t_page_policy and t_spill.
//
//go:embed t_u64/*.c t_u64/*.h t_u64/tartarus.json
//go:embed t_f64/*.c t_f64/*.h t_f64/tartarus.json
//go:embed t_os/*.c t_os/*.h t_os/tartarus.json
//go:embed t_page/*.c t_page/*.h t_page/tartarus.json
//go:embed t_atomic/*.c t_atomic/*.h t_atomic/*.S t_atomic/tartarus.json
//go:embed t_page_policy/*.c t_page_policy/*.h t_page_policy/tartarus.json
//go:embed t_spill/*.c t_spill/*.h t_spill/tartarus.json
var SpillProbeFS embed.FS
