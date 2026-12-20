# Host driver for the t_list fuzz harness (CP 7.24): builds fuzz_t_list.c
# with the hosted x86_64 runtime and fuzz_main_t_list.c, under ASan and
# UBSan, and runs STEPS random operations against the array reference model.
# Usage: make -C core/t_list fuzz-model STEPS=20000 [SEED=1]
# The L4 fuzz gate (M10) builds fuzz_t_list.c with libFuzzer instead.

ROOT := ../..
CC ?= cc
STEPS ?= 20000
SEED ?= 1
FUZZ_SRCS := fuzz_t_list.c fuzz_main_t_list.c t_list.c $(ROOT)/core/t_page/t_page.c \
	$(ROOT)/core/t_rtmath/t_rtmath.c \
	$(ROOT)/include/tartarus_runtime.c $(ROOT)/include/tartarus_rt_assert.c \
	$(ROOT)/arch/linux/t_os_sys.x86_64.S

.PHONY: fuzz-model

fuzz-model:
	@T=$$(mktemp -d); trap 'rm -f "$$T/fuzz_model"; rmdir "$$T"' EXIT; \
		$(CC) -std=c89 -pedantic-errors -Wall -Wextra -Werror -O1 -g \
			-fsanitize=address,undefined -fno-sanitize-recover=all \
			-I$(ROOT)/include/lanes/x86_64-gcc -I$(ROOT)/include -I. -I$(ROOT)/core/t_page \
			-o "$$T/fuzz_model" $(FUZZ_SRCS) || { echo "fuzz-model build FAILED"; exit 1; }; \
		"$$T/fuzz_model" $(STEPS) $(SEED) || { echo "fuzz-model run FAILED"; exit 1; }; \
		echo "fuzz-model: $(STEPS) steps, seed $(SEED), 0 mismatches"
