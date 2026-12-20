# C identifiers

Use these conventions for new Tier 0 interfaces, implementation names and generated C. Keep public function spellings stable during a constant migration. Update the generator first and regenerate all variants, including spill programs.

## Checked properties

- **Spelling (Dir 4.5, T-M25-D4-5).** Compare different spellings declared in one scope. Compare file-scope names, names with external linkage and macro names across the slice. Separate functions and sibling blocks can reuse local spellings. A parameter of a function type that declares no function (a function pointer, a function typedef, a callback parameter) is compared only with the other parameters of that prototype. A repeated declaration of one spelling is not a new collision.
- Compare ASCII names without regard to case. Treat each group as equivalent (`l/I/1`, `O/0`, `S/5`, `Z/2`, `B/8`, `rn/m`, `vv/w`) and reduce an underscore run to one underscore. The diagnostic points to the second spelling and links to the first. This MISRA check runs for C89 through C17. The C23 and C++ lanes carry no MISRA claim.
- **Portability budget.** Keep the complete name within 31 ASCII characters, including generated prefixes and suffixes. Check the longest suffix before accepting a generator name. For example, the map template reserves room for `_ITER_INVALIDATED`, which also covers `_CAPACITY`. Identifier significance and spelling similarity are separate checks. The length budget is a design requirement even where a generator or lint check does not yet enforce it.
- Verify the external-name assumption against the target's [implementation profile](impl/l2-dos16.md). The DOS16 probe distinguishes names differing only in case at character 31. C89 also allows implementations that distinguish only six initial external characters and ignore case. Tartarus deliberately does not support that limit or provide short-name exports. Use LONGNAME on z/OS. See [B13](v0.4.1/grill_me_questions_decisions.md).

## Review guidance

Require a meaningful whole-word distinction when names could be confused. Review the contract and units before selecting a word. The spelling checker cannot infer intent or select a safe replacement. Use the slice prefix, uppercase words for enum constants and lowercase words for functions.

| Role | Convention and meaning | Example |
| --- | --- | --- |
| Flag | FLAG plus the capability selected by an independently combinable bit | T_OS_FLAG_READ |
| Error | ERR plus the failed condition, including the affected object when needed | T_OS_ERR_BROKEN_PIPE |
| Status | OK for success, otherwise name the outcome. Reserve ERR for errors. Document retry and end conditions. | T_HOST_OK |
| Count | COUNT for a number of items or iterations, with the item named | SHA_ROUND_COUNT |
| Capacity | CAPACITY for how many items fit in the specified storage or geometry | T_MAP_CAPACITY |
| Limit | MAX or MIN for an inclusive bound. Document the unit and whether a terminator is included. | T_OS_PATH_MAX |
| Size | Name the quantity and unit, such as BYTES for a storage size or BITS for a width | T_MAP_KEY_PAGE_BYTES |
| Operation | Verb plus object when the slice prefix alone is insufficient | t_os_read |
| Query | Name the returned property. Use is or has for predicates. Retain established short API names. | t_map_cap |

For example, a map with one entry can have a capacity of sixteen. Its count changes on insertion. Its capacity need not change. For a paged map, document which geometry a constant describes and what the runtime query measures.

When migrating names, keep values and ABI stable, check users and generated bindings, refresh affected locks in dependency order, and test consumers. A renamed public constant is a source compatibility change. Do not introduce an alias that recreates the collision.
