/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef TARTARUS_GENERATED_BISON_PARSER_H
#define TARTARUS_GENERATED_BISON_PARSER_H

#ifdef __cplusplus
extern "C" {
#endif

/**
 * Parse a single integer token through the Bison-generated parser.
 * Returns 0 on success and writes the parsed value to *out_val, or -1 on error.
 */
int gbp_parse_int(int input, int *out_val);

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_GENERATED_BISON_PARSER_H */
