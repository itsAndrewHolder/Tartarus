/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/*
 * Wire primitives (CP 6.2): over every byte pattern of a 6-byte buffer and
 * every value, a write at offset 1 stores exactly the expected bytes, leaves
 * every other byte unchanged and reads back the value; reading the target
 * bytes and writing the result into a copy whose target bytes were all
 * flipped restores the original buffer exactly.
 */
static void wire_fill(t_u8 *buf, t_u8 *orig)
{
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        orig[i] = t_nondet_u8();
        buf[i] = orig[i];
    }
}

static void wire_flip(t_u8 *buf, t_u32 len)
{
    t_u32 i;
    for (i = (t_u32)1U; i <= len; ++i) {
        buf[i] = (t_u8)(buf[i] ^ (t_u8)0xFFU);
    }
}

static t_bool wire_same(const t_u8 *buf, const t_u8 *orig)
{
    t_u32 i;
    t_bool same = T_TRUE;
    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        if (buf[i] != orig[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

static t_u8 wire_byte(t_u32 v, t_u32 shift)
{
    return (t_u8)((v >> shift) & (t_u32)0xFFUL);
}

static void prove_wire16(void)
{
    t_u8 buf[6];
    t_u8 orig[6];
    t_u16 v = (t_u16)(t_nondet_u32() & (t_u32)0xFFFFUL);

    wire_fill(buf, orig);
    t_le16_write(&buf[1], v);
    t_assert(buf[1] == wire_byte((t_u32)v, (t_u32)0U));
    t_assert(buf[2] == wire_byte((t_u32)v, (t_u32)8U));
    t_assert(buf[0] == orig[0]);
    t_assert(buf[3] == orig[3]);
    t_assert(buf[4] == orig[4]);
    t_assert(buf[5] == orig[5]);
    t_assert(t_le16_read(&buf[1]) == v);

    wire_fill(buf, orig);
    t_be16_write(&buf[1], v);
    t_assert(buf[1] == wire_byte((t_u32)v, (t_u32)8U));
    t_assert(buf[2] == wire_byte((t_u32)v, (t_u32)0U));
    t_assert(buf[0] == orig[0]);
    t_assert(buf[3] == orig[3]);
    t_assert(buf[4] == orig[4]);
    t_assert(buf[5] == orig[5]);
    t_assert(t_be16_read(&buf[1]) == v);

    wire_fill(buf, orig);
    wire_flip(buf, (t_u32)2U);
    t_le16_write(&buf[1], t_le16_read(&orig[1]));
    t_assert(wire_same(buf, orig) == T_TRUE);

    wire_fill(buf, orig);
    wire_flip(buf, (t_u32)2U);
    t_be16_write(&buf[1], t_be16_read(&orig[1]));
    t_assert(wire_same(buf, orig) == T_TRUE);
}

static void prove_wire32(void)
{
    t_u8 buf[6];
    t_u8 orig[6];
    t_u32 v = t_nondet_u32();

    wire_fill(buf, orig);
    t_le32_write(&buf[1], v);
    t_assert(buf[1] == wire_byte(v, (t_u32)0U));
    t_assert(buf[2] == wire_byte(v, (t_u32)8U));
    t_assert(buf[3] == wire_byte(v, (t_u32)16U));
    t_assert(buf[4] == wire_byte(v, (t_u32)24U));
    t_assert(buf[0] == orig[0]);
    t_assert(buf[5] == orig[5]);
    t_assert(t_le32_read(&buf[1]) == v);

    wire_fill(buf, orig);
    t_be32_write(&buf[1], v);
    t_assert(buf[1] == wire_byte(v, (t_u32)24U));
    t_assert(buf[2] == wire_byte(v, (t_u32)16U));
    t_assert(buf[3] == wire_byte(v, (t_u32)8U));
    t_assert(buf[4] == wire_byte(v, (t_u32)0U));
    t_assert(buf[0] == orig[0]);
    t_assert(buf[5] == orig[5]);
    t_assert(t_be32_read(&buf[1]) == v);

    wire_fill(buf, orig);
    wire_flip(buf, (t_u32)4U);
    t_le32_write(&buf[1], t_le32_read(&orig[1]));
    t_assert(wire_same(buf, orig) == T_TRUE);

    wire_fill(buf, orig);
    wire_flip(buf, (t_u32)4U);
    t_be32_write(&buf[1], t_be32_read(&orig[1]));
    t_assert(wire_same(buf, orig) == T_TRUE);
}

int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32();
    t_u32 x = t_nondet_u32();
    t_u32 n = t_nondet_u32();

    t_u32 sum = t_wrap_add_u32(a, b);
    t_u32 sum_comm = t_wrap_add_u32(b, a);
    t_u32 prod = t_wrap_mul_u32(a, b);
    (void)prod;
    t_assert(sum == sum_comm);
    t_assert(t_wrap_sub_u32(sum, b) == a);

    t_assert(t_wrap_mul_u32(a, (t_u32)1U) == a);
    t_assert(t_wrap_mul_u32(a, (t_u32)0U) == (t_u32)0U);
    t_assert(t_wrap_mul_u32(a, (t_u32)3U) == t_wrap_add_u32(t_wrap_add_u32(a, a), a));
    t_assert(t_wrap_mul_u32(a, (t_u32)0U) == (t_u32)0U);

    t_assert(t_rotl_u32(x, (t_u32)0U) == x);
    t_assert(t_rotr_u32(x, (t_u32)0U) == x);
    t_assert(t_rotr_u32(t_rotl_u32(x, n), n) == x);

    prove_wire16();
    prove_wire32();
    return 0;
}
