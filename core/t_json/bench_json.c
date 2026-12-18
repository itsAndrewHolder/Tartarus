/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"
#include "tartarus_bench.h"

static const t_u8 input[] =
    "{\"contract\":[\"header\",\"source\",\"test\"],\"version\":2,\"portable\":true}";

static void bench_work(void *ctx, t_u32 count)
{
    t_json_parser_t parser;
    t_json_tok_t tokens[16];
    t_u32 token_count;
    t_u32 i;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        t_json_status_t status = t_json_init(&parser);
        t_assert(status == T_JSON_OK);
        status = t_json_parse(&parser, input, (t_u32)sizeof(input) - 1U,
                              tokens, (t_u32)16U, &token_count);
        t_assert(status == T_JSON_OK && token_count > 0U);
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)100000UL, (t_u32)4U, (t_u32)(100000UL * (sizeof(input) - 1UL))
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("json", &result) ? 0 : 1;
}
