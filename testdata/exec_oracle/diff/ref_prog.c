#include <stdio.h>
#include <string.h>
#include <unistd.h>

static int dump_stream(FILE *fp, const char *label) {
    char cwd[512];
    if (getcwd(cwd, sizeof(cwd)) == NULL) {
        return 2;
    }
    printf("\033[32m%s/%s\033[0m\n", cwd, label);
    char line[256];
    while (fgets(line, sizeof(line), fp) != NULL) {
        fputs(line, stdout);
    }
    return 0;
}

int main(int argc, char **argv) {
    if (argc == 3 && strcmp(argv[1], "--tag") == 0) {
        return dump_stream(stdin, argv[2]);
    }
    if (argc == 3 && strcmp(argv[1], "--file") == 0) {
        FILE *fp = fopen(argv[2], "r");
        if (fp == NULL) {
            fprintf(stderr, "cannot open %s\n", argv[2]);
            return 2;
        }
        int rc = dump_stream(fp, argv[2]);
        fclose(fp);
        return rc;
    }
    fprintf(stderr, "usage: prog --tag <name> | --file <path>\n");
    return 2;
}
