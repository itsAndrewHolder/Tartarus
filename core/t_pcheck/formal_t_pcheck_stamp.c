/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

/*
 * CBMC proof of the stamp parser on a whole stamp (CP 9.13m): 51 written-out
 * bytes, with a 1 as the schema and with seven other bytes there, among them
 * the ones that end a field, a line or the comment. Only the 1 is accepted, and
 * then each field is where it stands in the text; else every field is empty.
 * An arbitrary byte there is too much for the prover: every position after it
 * is then arbitrary too. Any text of 6 bytes: formal_t_pcheck.c. Longer values
 * and the fields of schema 2 are left to the unit tests.
 */

/* Bytes of the stamp, and where its four values stand. */
enum { STAMP_BYTES = 51, VERSION_AT = 26, SCHEMA_AT = 35, ENV_AT = 41, MEM_AT = 47 };

/* The bytes that stand for the schema. */
enum { SCHEMAS = 8 };

/* sp is the one byte at offset, or empty when the stamp was not accepted. */
static void check_span(const t_pcheck_span_t *sp, t_u32 offset, t_bool accepted)
{
    if (accepted == T_TRUE) {
        t_assert((sp->offset == offset) && (sp->length == (t_u32)1U));
    } else {
        t_assert((sp->offset == (t_u32)0U) && (sp->length == (t_u32)0U));
    }
}

static void prove_stamp(t_u8 schema)
{
    static const char text[] = "/* @tartarus-file version=1 schema=1 env=a mem=b */";
    const t_bool good = (schema == (t_u8)'1') ? T_TRUE : T_FALSE;
    t_u8 buf[STAMP_BYTES];
    t_pcheck_stamp_t stamp;
    t_i32 rc;
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)STAMP_BYTES; ++i) {
        buf[i] = (t_u8)text[i];
    }
    buf[SCHEMA_AT] = schema;
    rc = t_pcheck_parse_stamp(buf, (t_u32)STAMP_BYTES, &stamp);
    t_assert(rc == ((good == T_TRUE) ? (t_i32)T_PCHECK_STAMP_OK
                                     : (t_i32)T_PCHECK_STAMP_MALFORMED));
    t_assert(stamp.schema == ((good == T_TRUE) ? (t_u32)1U : (t_u32)0U));
    t_assert(stamp.kind == (t_u32)T_PCHECK_STAMP_KIND_NONE);
    check_span(&stamp.version, (t_u32)VERSION_AT, good);
    check_span(&stamp.env, (t_u32)ENV_AT, good);
    check_span(&stamp.mem, (t_u32)MEM_AT, good);
    t_assert((stamp.compliance.length == (t_u32)0U) && (stamp.profile.length == (t_u32)0U));
    t_assert(stamp.reason.length == (t_u32)0U);
    t_assert(t_pcheck_has_provenance_stamp(buf, (t_u32)STAMP_BYTES) == good);
}

int main(void)
{
    static const t_u8 schemas[SCHEMAS] = {
        (t_u8)'1', (t_u8)'2', (t_u8)'0', (t_u8)' ', (t_u8)'\n', (t_u8)'\r', (t_u8)'*', 0U
    };
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)SCHEMAS; ++i) {
        prove_stamp(schemas[i]);
    }
    return 0;
}
