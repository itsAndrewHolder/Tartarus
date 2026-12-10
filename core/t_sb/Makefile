# Host driver for the t_sb fuzz harness (CP 7.11): builds fuzz_t_sb.c
# with the hosted x86_64 runtime and fuzz_main_t_sb.c, under ASan and
# UBSan, and runs STEPS random append sequences on a fixed and a paged
# t_sb against the harness's reference model.
# Usage: make -C core/t_sb fuzz-model STEPS=10000 [SEED=1]
# The L4 fuzz gate (M10) builds fuzz_t_sb.c with libFuzzer instead.

ROOT := ../..
CC ?= cc
STEPS ?= 10000
SEED ?= 1
FUZZ_SRCS := fuzz_t_sb.c fuzz_main_t_sb.c t_sb.c $(ROOT)/core/t_fmt/t_fmt.c \
	$(ROOT)/core/t_page/t_page.c \
	$(ROOT)/core/t_u64/t_u64_native.c $(ROOT)/core/t_rtmath/t_rtmath.c \
	$(ROOT)/include/tartarus_runtime.c $(ROOT)/include/tartarus_rt_assert.c \
	$(ROOT)/arch/linux/t_rt_asm.x86_64.S

.PHONY: fuzz-model

fuzz-model:
	@T=$$(mktemp -d); trap 'rm -f "$$T/fuzz_model"; rmdir "$$T"' EXIT; \
		$(CC) -std=c89 -pedantic-errors -Wall -Wextra -Werror -O1 -g \
			-fsanitize=address,undefined -fno-sanitize-recover=all \
			-I$(ROOT)/include/lanes/x86_64-gcc -I$(ROOT)/include -I$(ROOT)/core/t_page \
			-I$(ROOT)/core/t_u64 -I$(ROOT)/core/t_fmt -I. \
			-o "$$T/fuzz_model" $(FUZZ_SRCS) || { echo "fuzz-model build FAILED"; exit 1; }; \
		"$$T/fuzz_model" $(STEPS) $(SEED) || { echo "fuzz-model run FAILED"; exit 1; }; \
		echo "fuzz-model: $(STEPS) steps, seed $(SEED), 0 mismatches"
