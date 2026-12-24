# Host driver for the t_list fuzz harness (CP 7.24): builds fuzz_t_list.c
# with the hosted x86_64 runtime and fuzz_main_t_list.c, under ASan and
# UBSan, and runs STEPS random operations against the array reference model.
# Usage: make -C core/t_list fuzz-model STEPS=20000 [SEED=1]
# fuzz-model-wide does the same with t_list_wide and fuzz_t_list_wide.c (CP 9.13k).
# The L4 fuzz gate (M10) builds fuzz_t_list.c with libFuzzer instead.

ROOT := ../..
CC ?= cc
STEPS ?= 20000
SEED ?= 1
FUZZ_DEPS := $(ROOT)/core/t_page/t_page.c \
	$(ROOT)/core/t_rtmath/t_rtmath.c \
	$(ROOT)/include/tartarus_runtime.c $(ROOT)/include/tartarus_rt_assert.c \
	$(ROOT)/arch/linux/t_os_sys.x86_64.S
FUZZ_SRCS := fuzz_t_list.c fuzz_main_t_list.c t_list.c

.PHONY: fuzz-model fuzz-model-wide

fuzz-model-wide: FUZZ_SRCS := fuzz_t_list_wide.c fuzz_main_t_list_wide.c t_list_wide.c

fuzz-model fuzz-model-wide:
	@T=$$(mktemp -d); trap 'rm -f "$$T/fuzz_model"; rmdir "$$T"' EXIT; \
		$(CC) -std=c89 -pedantic-errors -Wall -Wextra -Werror -O1 -g \
			-fsanitize=address,undefined -fno-sanitize-recover=all \
			-I$(ROOT)/include/lanes/x86_64-gcc -I$(ROOT)/include -I. -I$(ROOT)/core/t_page \
			-o "$$T/fuzz_model" $(FUZZ_SRCS) $(FUZZ_DEPS) || { echo "$@ build FAILED"; exit 1; }; \
		"$$T/fuzz_model" $(STEPS) $(SEED) || { echo "$@ run FAILED"; exit 1; }; \
		echo "$@: $(STEPS) steps, seed $(SEED), 0 mismatches"
