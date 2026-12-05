# Grill-me decisions: 16-bit DOS floating point (2026-12-04)

Trigger: CP 2.10's implementation-defined probe found that the 16-bit DOS lane cannot link C code using `float`/`double` (`math87l.lib` absent), and that the lane's 16→32-bit fallback treats any undefined reference (Watcom E2028) as a reason to fall back, so such code silently ran in 32-bit mode.

Research before asking:
- Cause: `docker/Dockerfile` (watcom-extractor stage) copies only `lib286/dos` and `lib386/dos`. Open Watcom keeps its 32-bit math libraries inside `lib386/dos` (so 32-bit float always worked) but its 16-bit ones one level up in `lib286/` (`math87l.lib`, `mathl.lib`, `emu87.lib`, `noemu87.lib`, about 210 KB in the pinned 2026-11-01 snapshot). An omission since the lane was built, never exercised.
- Proof: with those four files on wlink's libpath, the CP 2.10 probe (with `probe_float.c`) links in the 16-bit large model and runs under FreeDOS: `float_binary32=1`, `double_binary64=1`, `T_DOS_EXIT:0`.
- Alternatives surveyed (Andrew asked): gcc-ia16/newlib-ia16 (float support on DOS undocumented in the pages read, small/medium models only documented, last documented DOS release 2020, would lose Watcom OMF line records used by CP 2.4); Smaller C (lists floating point as missing); bcc/dev86, Pacific C (no documented float); Digital Mars (not confirmed open source). None better than Watcom's own libraries.
- Stored Layer 2 rule (EverOS, 2026-12-01): fall back to 32-bit only on >64 KB object or segment overflow, or explicit 64-bit integer use.

| Q# | Decision | Option | Notes / conditions |
| --- | --- | --- | --- |
| Q1 | Ship Open Watcom's own 16-bit math libraries from the pinned snapshot | Recommended | Andrew: "If Watcom's official libs are available, then that might be the best choice." Confirmed accidental omission. No new tool. |
| Q2 | Fallback only on size/segment overflow or Watcom 64-bit integer helpers (`__I8*`/`__U8*`); any other undefined reference fails the 16-bit lane with the linker message | Recommended | Andrew asked which option best fits Tier 0's goal of complete C capability; answer: this one keeps DOS coverage for large and 64-bit programs and turns hidden gaps into loud failures. Locked on the second ask. Matches the stored Layer 2 rule. |
| Q3 | Do it now, as CP 2.10a on m2, before CP 2.11 | Recommended | Andrew: "If this is something that we're missing, then now is likely the best option." |

Plan patch: new card CP 2.10a in `checkpoints/M2.md`; `STATE.md` Next → CP 2.10a.
