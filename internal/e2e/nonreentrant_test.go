package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// hiddenStateCalls has one call of each function in diag.HiddenStates, with the
// parameters of hiddenStateArgs. "-" as its header: the C library of the image
// does not declare it, so the example does, as a user would.
const hiddenStateCalls = `
strtok|string.h|strtok(s, cs)
strerror|string.h|strerror(n)
strerror_l|string.h|strerror_l(n, (locale_t)v)
strsignal|string.h|strsignal(n)
asctime|time.h|asctime(tm)
ctime|time.h|ctime(t)
gmtime|time.h|gmtime(t)
localtime|time.h|localtime(t)
getdate|time.h|getdate(cs)
rand|stdlib.h|rand()
srand|stdlib.h|srand(u)
tmpnam|stdio.h|tmpnam(s)
getenv|stdlib.h|getenv(cs)
setlocale|locale.h|setlocale(LC_ALL, cs)
std::locale::global|locale|std::locale::global(std::locale::classic())
localeconv|locale.h|localeconv()
nl_langinfo|langinfo.h|nl_langinfo(CODESET)
catgets|nl_types.h|catgets((nl_catd)v, 1, 1, cs)
mblen|stdlib.h|mblen(cs, 4U)
mbtowc|stdlib.h|mbtowc(w, cs, 4U)
wctomb|stdlib.h|wctomb(s, L'a')
mbrlen|wchar.h|mbrlen(cs, 4U, NULL)
mbrtowc|wchar.h|mbrtowc(w, cs, 4U, NULL)
wcrtomb|wchar.h|wcrtomb(s, L'a', NULL)
mbsrtowcs|wchar.h|mbsrtowcs(w, &cs, 4U, NULL)
wcsrtombs|wchar.h|wcsrtombs(s, (const wchar_t **)v, 4U, NULL)
mbsnrtowcs|wchar.h|mbsnrtowcs(w, &cs, 4U, 4U, NULL)
wcsnrtombs|wchar.h|wcsnrtombs(s, (const wchar_t **)v, 4U, 4U, NULL)
mbrtoc8|-size_t mbrtoc8(unsigned char *a, const char *b, size_t c, mbstate_t *d)|mbrtoc8((unsigned char *)v, cs, 4U, NULL)
mbrtoc16|uchar.h|mbrtoc16((char16_t *)v, cs, 4U, NULL)
mbrtoc32|uchar.h|mbrtoc32((char32_t *)v, cs, 4U, NULL)
c8rtomb|-size_t c8rtomb(char *a, unsigned char b, mbstate_t *c)|c8rtomb(s, 'a', NULL)
c16rtomb|uchar.h|c16rtomb(s, (char16_t)97, NULL)
c32rtomb|uchar.h|c32rtomb(s, (char32_t)97, NULL)
lgamma|math.h|lgamma(d)
lgammaf|math.h|lgammaf((float)d)
lgammal|math.h|lgammal((long double)d)
gamma|math.h|gamma(d)
gammaf|math.h|gammaf((float)d)
gammal|math.h|gammal((long double)d)
ecvt|stdlib.h|ecvt(d, 3, &n, &n)
fcvt|stdlib.h|fcvt(d, 3, &n, &n)
qecvt|stdlib.h|qecvt((long double)d, 3, &n, &n)
qfcvt|stdlib.h|qfcvt((long double)d, 3, &n, &n)
l64a|stdlib.h|l64a(1L)
random|stdlib.h|random()
srandom|stdlib.h|srandom(u)
initstate|stdlib.h|initstate(u, s, 64U)
setstate|stdlib.h|setstate(s)
drand48|stdlib.h|drand48()
lrand48|stdlib.h|lrand48()
mrand48|stdlib.h|mrand48()
srand48|stdlib.h|srand48(1L)
seed48|stdlib.h|seed48(x)
lcong48|stdlib.h|lcong48(x)
setenv|stdlib.h|setenv(cs, cs, 1)
unsetenv|stdlib.h|unsetenv(cs)
putenv|stdlib.h|putenv(s)
clearenv|stdlib.h|clearenv()
getopt|unistd.h|getopt(n, av, cs)
getopt_long|getopt.h|getopt_long(n, av, cs, (const struct option *)v, &n)
getopt_long_only|getopt.h|getopt_long_only(n, av, cs, (const struct option *)v, &n)
basename|libgen.h|basename(s)
dirname|libgen.h|dirname(s)
hcreate|search.h|hcreate(4U)
hsearch|search.h|hsearch(*(ENTRY *)v, FIND)
hdestroy|search.h|hdestroy()
dlerror|dlfcn.h|dlerror()
re_comp|-char *re_comp(const char *a)|re_comp(cs)
re_exec|-int re_exec(const char *a)|re_exec(cs)
crypt|crypt.h|crypt(cs, cs)
encrypt|-void encrypt(char a[64], int b)|encrypt(s, n)
setkey|-void setkey(const char *a)|setkey(cs)
readdir|dirent.h|readdir((DIR *)v)
readdir64|dirent.h|readdir64((DIR *)v)
ttyname|unistd.h|ttyname(n)
ptsname|stdlib.h|ptsname(n)
ctermid|stdio.h|ctermid(NULL)
cuserid|stdio.h|cuserid(NULL)
getpass|unistd.h|getpass(cs)
getlogin|unistd.h|getlogin()
getusershell|unistd.h|getusershell()
setusershell|unistd.h|setusershell()
endusershell|unistd.h|endusershell()
getpwnam|pwd.h|getpwnam(cs)
getpwuid|pwd.h|getpwuid(0U)
getpwent|pwd.h|getpwent()
setpwent|pwd.h|setpwent()
endpwent|pwd.h|endpwent()
fgetpwent|pwd.h|fgetpwent((FILE *)v)
getgrnam|grp.h|getgrnam(cs)
getgrgid|grp.h|getgrgid(0U)
getgrent|grp.h|getgrent()
setgrent|grp.h|setgrent()
endgrent|grp.h|endgrent()
fgetgrent|grp.h|fgetgrent((FILE *)v)
getspnam|shadow.h|getspnam(cs)
getspent|shadow.h|getspent()
setspent|shadow.h|setspent()
endspent|shadow.h|endspent()
fgetspent|shadow.h|fgetspent((FILE *)v)
sgetspent|shadow.h|sgetspent(cs)
getnetgrent|netdb.h|getnetgrent(&s, &s, &s)
setnetgrent|netdb.h|setnetgrent(cs)
endnetgrent|netdb.h|endnetgrent()
getutxent|utmpx.h|getutxent()
getutxid|utmpx.h|getutxid((const struct utmpx *)v)
getutxline|utmpx.h|getutxline((const struct utmpx *)v)
pututxline|utmpx.h|pututxline((const struct utmpx *)v)
setutxent|utmpx.h|setutxent()
endutxent|utmpx.h|endutxent()
getutent|utmp.h|getutent()
getutid|utmp.h|getutid((const struct utmp *)v)
getutline|utmp.h|getutline((const struct utmp *)v)
pututline|utmp.h|pututline((const struct utmp *)v)
setutent|utmp.h|setutent()
endutent|utmp.h|endutent()
inet_ntoa|arpa/inet.h|inet_ntoa(*(struct in_addr *)v)
ether_ntoa|netinet/ether.h|ether_ntoa((struct ether_addr *)v)
ether_aton|netinet/ether.h|ether_aton(cs)
gethostbyname|netdb.h|gethostbyname(cs)
gethostbyname2|netdb.h|gethostbyname2(cs, 2)
gethostbyaddr|netdb.h|gethostbyaddr(v, 4U, 2)
gethostent|netdb.h|gethostent()
sethostent|netdb.h|sethostent(n)
endhostent|netdb.h|endhostent()
getnetbyname|netdb.h|getnetbyname(cs)
getnetbyaddr|netdb.h|getnetbyaddr(u, 2)
getnetent|netdb.h|getnetent()
setnetent|netdb.h|setnetent(n)
endnetent|netdb.h|endnetent()
getprotobyname|netdb.h|getprotobyname(cs)
getprotobynumber|netdb.h|getprotobynumber(n)
getprotoent|netdb.h|getprotoent()
setprotoent|netdb.h|setprotoent(n)
endprotoent|netdb.h|endprotoent()
getservbyname|netdb.h|getservbyname(cs, cs)
getservbyport|netdb.h|getservbyport(n, cs)
getservent|netdb.h|getservent()
setservent|netdb.h|setservent(n)
endservent|netdb.h|endservent()
getrpcbyname|netdb.h|getrpcbyname(cs)
getrpcbynumber|netdb.h|getrpcbynumber(n)
getrpcent|netdb.h|getrpcent()
setrpcent|netdb.h|setrpcent(n)
endrpcent|netdb.h|endrpcent()
getaliasbyname|aliases.h|getaliasbyname(cs)
getaliasent|aliases.h|getaliasent()
setaliasent|aliases.h|setaliasent()
endaliasent|aliases.h|endaliasent()
getmntent|mntent.h|getmntent((FILE *)v)
getfsent|fstab.h|getfsent()
getfsspec|fstab.h|getfsspec(cs)
getfsfile|fstab.h|getfsfile(cs)
setfsent|fstab.h|setfsent()
endfsent|fstab.h|endfsent()
getttyent|ttyent.h|getttyent()
getttynam|ttyent.h|getttynam(cs)
setttyent|ttyent.h|setttyent()
endttyent|ttyent.h|endttyent()
dbm_fetch|-box_t dbm_fetch(void *a, box_t b)|dbm_fetch(v, *(box_t *)v)
dbm_firstkey|-box_t dbm_firstkey(void *a)|dbm_firstkey(v)
dbm_nextkey|-box_t dbm_nextkey(void *a)|dbm_nextkey(v)
`

const (
	hiddenStateArgs = "char *s, const char *cs, int n, unsigned int u, double d, void *v, wchar_t *w, unsigned short *x, char **av, const time_t *t, struct tm *tm"
	hiddenStateVoid = "(void)s; (void)cs; (void)n; (void)u; (void)d; (void)v; (void)w; (void)x; (void)av; (void)t; (void)tm;"
)

// reentrantTwins stand beside the calls: the same work in the memory of the
// caller, and names that look like one of the table. None is a finding.
const reentrantTwins = `char *t_strtok(char *s, const char *cs, char **at) { return strtok_r(s, cs, at); }
int t_strerror(int n, char *s) { return (int)(strerror_r(n, s, 4U) != 0); }
int t_getpwnam(const char *cs, void *v, char *s) { return getpwnam_r(cs, (struct passwd *)v, s, 4U, (struct passwd **)v); }
size_t t_mbrtowc(wchar_t *w, const char *cs, mbstate_t *m) { return mbrtowc(w, cs, 4U, m); }
size_t t_wcrtomb(char *s) { mbstate_t m; memset(&m, 0, sizeof(m)); return wcrtomb(s, L'a', &m); }
char *t_ctermid(char *s) { return ctermid(s); }
double t_erand48(unsigned short *x) { return erand48(x); }
size_t t_size(void) { return sizeof(rand()); }
`

// reentrantOwnC is code of a user that has a name of the table for itself.
const reentrantOwnC = `#include "probe.h"
static t_u32 random(t_u32 *state) { *state = (*state * 5U) + 1U; return *state; }
static t_u32 gamma(t_u32 level) { return level + 1U; }
extern t_u32 encrypt(t_u8 *to, const t_u8 *from, t_u32 n);
t_u32 encrypt(t_u8 *to, const t_u8 *from, t_u32 n) { to[0] = from[0]; return n; }
t_u32 own_names(t_u32 *state, t_u8 *to) { t_u8 one = 1U; return random(state) + gamma(2U) + encrypt(to, &one, 1U); }
`

const reentrantOwnCxx = `#include "probe.h"
class Source { public: t_u32 random() { return ++state_; } t_u32 rand() { return ++state_; } private: t_u32 state_ = 0U; };
namespace mine { static t_u32 drand48(t_u32 v) { return v + 1U; } }
t_u32 own_names(Source &from) { return from.random() + from.rand() + mine::drand48(1U); }
`

type hiddenCall struct{ name, header, call string }

func hiddenCalls(t *testing.T) []hiddenCall {
	t.Helper()
	var out []hiddenCall
	have := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(hiddenStateCalls), "\n") {
		part := strings.Split(line, "|")
		out = append(out, hiddenCall{part[0], part[1], part[2]})
		have[part[0]] = true
	}
	for _, row := range diag.HiddenStates {
		if !have[row.Name] {
			t.Errorf("%s is in diag.HiddenStates and has no example here", row.Name)
		}
		delete(have, row.Name)
	}
	for name := range have {
		t.Errorf("%s has an example and no row in diag.HiddenStates", name)
	}
	return out
}

// hiddenStateSource calls each function and takes its address. want tells for
// each line which function it uses.
func hiddenStateSource(calls []hiddenCall, std string) (source string, want map[int]string) {
	cxx := strings.HasPrefix(std, "c++")
	if cxx && std != "c++17" { // <uchar.h> has char8_t and its two functions
		calls = slices.Clone(calls)
		for i, one := range calls {
			switch one.name {
			case "mbrtoc8":
				calls[i] = hiddenCall{one.name, "uchar.h", "mbrtoc8((char8_t *)v, cs, 4U, NULL)"}
			case "c8rtomb":
				calls[i] = hiddenCall{one.name, "uchar.h", "c8rtomb(s, (char8_t)97, NULL)"}
			}
		}
	}
	if !cxx { // the members of the C++ library
		calls = slices.DeleteFunc(slices.Clone(calls), func(one hiddenCall) bool { return strings.Contains(one.name, "::") })
	}
	heads := map[string]bool{"stdio.h": true, "stdlib.h": true, "string.h": true, "time.h": true, "wchar.h": true, "locale.h": true}
	var own []string
	for _, one := range calls {
		if decl, byHand := strings.CutPrefix(one.header, "-"); byHand {
			own = append(own, decl)
		} else {
			heads[one.header] = true
		}
	}
	names := make([]string, 0, len(heads))
	for head := range heads {
		names = append(names, head)
	}
	sort.Strings(names)
	lines := []string{`#include "probe.h"`}
	for _, head := range names {
		lines = append(lines, "#include <"+head+">")
	}
	if cxx {
		lines = append(lines, `extern "C" {`)
	}
	for _, decl := range own {
		lines = append(lines, "extern "+decl+";")
	}
	if cxx {
		lines = append(lines, "}")
	}
	lines = append(lines, "typedef void (*any_t)(void);", "extern void keep(any_t f);")
	lines = append(lines, strings.Split(strings.TrimSpace(reentrantTwins), "\n")...)
	want = map[int]string{}
	for _, one := range calls {
		lines = append(lines, fmt.Sprintf("void use_%s(%s) { %s", strings.ReplaceAll(one.name, ":", "_"), hiddenStateArgs, hiddenStateVoid), "    (void)"+one.call+"; }")
		want[len(lines)] = one.name
		if !cxx || one.name != "lgamma" { // C++ has three of them
			lines = append(lines, fmt.Sprintf("void hand_%s(void) { keep((any_t)&%s); }", strings.ReplaceAll(one.name, ":", "_"), one.name))
			want[len(lines)] = one.name
		}
	}
	return strings.Join(lines, "\n") + "\n", want
}

// staticMemoryHeader is what the examples below share.
const staticMemoryHeader = `#ifndef PROBE_H
#define PROBE_H
#include "tartarus.h"
typedef struct { t_u32 kind; t_u32 size; } rec_t;
typedef struct { t_u32 id; rec_t in; } nest_t;
typedef union { t_u8 one; t_u32 all; } choice_t;
typedef struct { t_u8 *ptr; t_u32 len; } box_t;
typedef struct { t_u32 used; t_u32 val; } slot_t;
typedef struct node_s { struct node_s *next; t_u32 val; } node_t;
typedef struct { t_u32 head; rec_t items[4]; } ring_t;
typedef t_u32 (*op_t)(t_u32 a);
extern rec_t outside;
extern const rec_t outside_const;
extern t_u32 look(const t_u8 *p, t_u32 n);
extern t_u32 look_rec(const rec_t *p);
extern t_u32 read_into(t_u8 *p, t_u32 n);
extern t_u8 *w_again(t_u32 a);
extern void take(t_u8 *p);
#endif
`

// staticMemoryC89 holds the ways to hand out static memory that every C tier has.
// A line with /*@nr*/ is a finding; every other one is right code.
const staticMemoryC89 = `#include "probe.h"
static t_u8 file_bytes[32];
static t_u8 behind_bytes[16];
static t_u8 *behind = behind_bytes;
static t_u8 helper_bytes[16];
static t_u8 passed_bytes[16];
static t_u8 ring_bytes[4][16];
static t_u32 ring_at;
static const t_u8 const_bytes[4] = { 1U, 2U, 3U, 4U };
static const rec_t const_table[2] = { { 1U, 2U }, { 3U, 4U } };
static rec_t one;
static t_u32 one_ready;
static rec_t inner;
static slot_t pool[8];
static t_u8 pool_used[8];
static node_t nodes[8];
static node_t *free_nodes;
static t_u32 nodes_ready;
static rec_t settings[4];
static t_u8 arena[256];
static t_u32 arena_at;
static t_u32 cached_for;
static rec_t cached;
static t_u32 busy;
static ring_t ring;
static t_u8 rows[4][16];
static t_u32 row_at;
static t_u8 full_rows[4][16];
static t_u32 full_at;
static t_u8 short_rows[256][4];
static t_u8 short_at;
static t_u8 aligned[256];
static t_u32 aligned_at;
static t_u32 set_first;
static rec_t set_first_rec;
static t_u32 toggled;
static rec_t toggled_rec;
static t_u32 was_ready;
static rec_t was_rec;
static t_u32 words_ready;
static rec_t words_rec;
static rec_t never_marked;
static t_u32 seq;
static t_u8 texts[4][32];
static t_u32 text_keys[4];
static slot_t marked;
static rec_t once_rec;
static t_u32 once_count;
static rec_t counted_rec;
static rec_t spread[4];
static rec_t small_recs[260];
static t_u8 small_arena[256];
static slot_t owned[4];
static rec_t picked[4];
static const t_u32 picked_keys[4] = { 3U, 5U, 7U, 9U };
static rec_t *r_entry_of_number(t_u32 which) { return &picked[which]; }
static t_u8 *w_get_bytes(t_u32 a) { helper_bytes[0] = (t_u8)a; return helper_bytes; /*@nr*/ }
static t_u8 *pass_bytes(void) { return passed_bytes; }
static void w_set_out(t_u32 a, t_u8 **out) { helper_bytes[0] = (t_u8)a; *out = helper_bytes; /*@nr*/ }
static void pass_out(t_u8 **out) { *out = passed_bytes; }
static void fill(t_u8 *p, t_u32 a) { p[0] = (t_u8)a; }
static void bump(t_u32 *p) { ++*p; }
static void spread_set(t_u32 i, t_u32 a) { spread[i].size = a; }
static void set_up_once(rec_t *p, t_u32 a) { if (p->kind == 0U) { p->kind = 1U; p->size = a; } }
static void set_up_again(rec_t *p, t_u32 a) { if (p->kind == 0U) { p->size = a; } }
static t_bool taken_now(t_u32 *mark) { if (*mark != 0U) { return T_FALSE; } *mark = 1U; return T_TRUE; }
static t_u32 op_add(t_u32 a) { return a + 1U; }
static t_u32 op_sub(t_u32 a) { return (a > 0U) ? (a - 1U) : 0U; }
static const rec_t *entry(t_u32 a) { return &const_table[a & 1U]; }
static rec_t *scratch_rec(void) { return &inner; }
static t_u32 sum(const t_u8 *p, t_u32 n) { t_u32 i; t_u32 s = 0U; for (i = 0U; i < n; ++i) { s += (t_u32)p[i]; } return s; }
t_u8 *w_array(t_u32 a) { static t_u8 buf[32]; buf[0] = (t_u8)a; return buf; /*@nr*/ }
rec_t *w_struct(t_u32 a) { static rec_t r; r.kind = 1U; r.size = a; return &r; /*@nr*/ }
t_u32 *w_scalar(t_u32 a) { static t_u32 v; v = a; return &v; /*@nr*/ }
choice_t *w_union(t_u32 a) { static choice_t c; c.all = a; return &c; /*@nr*/ }
t_u8 *w_block(t_u32 a) { if (a != 0U) { static t_u8 b[16]; b[0] = (t_u8)a; return b; /*@nr*/ } return NULL; }
t_u8 *w_file(t_u32 a) { file_bytes[0] = (t_u8)a; return file_bytes; /*@nr*/ }
rec_t *w_extern(t_u32 a) { outside.kind = 1U; outside.size = a; return &outside; /*@nr*/ }
const t_u8 *w_const(t_u32 a) { static t_u8 buf[32]; buf[0] = (t_u8)a; return buf; /*@nr*/ }
t_bytes_mut_t w_view(t_u32 a) { static t_u8 buf[32]; t_bytes_mut_t v; buf[0] = (t_u8)a; v.ptr = buf; v.len = 32U; return v; /*@nr*/ }
box_t w_box(t_u32 a) { static t_u8 buf[16]; box_t box; buf[0] = (t_u8)a; box.ptr = buf; box.len = 16U; return box; /*@nr*/ }
void w_out(t_u32 a, t_u8 **out) { static t_u8 buf[16]; buf[0] = (t_u8)a; *out = buf; /*@nr*/ }
void w_out_const(t_u32 a, const t_u8 **out) { static t_u8 buf[16]; buf[0] = (t_u8)a; *out = buf; /*@nr*/ }
void w_out_array(t_u32 a, t_u8 *outs[], t_u32 i) { static t_u8 buf[16]; buf[0] = (t_u8)a; outs[i] = buf; /*@nr*/ }
void w_out_member(t_u32 a, box_t *box) { static t_u8 buf[16]; buf[0] = (t_u8)a; box->ptr = buf; /*@nr*/ box->len = 16U; }
void w_out_whole(t_u32 a, box_t *box) { static t_u8 buf[16]; box_t b; buf[0] = (t_u8)a; b.ptr = buf; b.len = 16U; *box = b; /*@nr*/ }
t_u8 *w_local(t_u32 a) { static t_u8 buf[16]; t_u8 *p = buf; buf[0] = (t_u8)a; return p; /*@nr*/ }
t_u8 *w_behind(t_u32 a) { behind_bytes[0] = (t_u8)a; return behind; /*@nr*/ }
t_u8 *w_choice(t_u32 a, t_u8 *other) { static t_u8 buf[16]; buf[0] = (t_u8)a; return (a > 0U) ? buf : other; /*@nr*/ }
t_u8 *w_comma(t_u32 a) { static t_u8 buf[16]; return (buf[0] = (t_u8)a, buf); /*@nr*/ }
void *w_cast(t_u32 a) { static rec_t r; r.size = a; return (void *)&r; /*@nr*/ }
t_u8 *w_sum(t_u32 a) { static t_u8 buf[16]; buf[a & 7U] = (t_u8)a; return buf + (a & 7U); /*@nr*/ }
t_u8 *w_element(t_u32 a) { static t_u8 buf[16]; buf[a & 7U] = (t_u8)a; return &buf[a & 7U]; /*@nr*/ }
t_u32 *w_member(t_u32 a) { static rec_t r; r.size = a; return &r.size; /*@nr*/ }
t_u32 *w_nested(t_u32 a) { static nest_t n; n.in.size = a; return &n.in.size; /*@nr*/ }
t_u8 *w_helper(t_u32 a) { passed_bytes[0] = (t_u8)a; return pass_bytes(); /*@nr*/ }
void w_helper_out(t_u32 a, t_u8 **out) { passed_bytes[0] = (t_u8)a; pass_out(out); /*@nr*/ }
t_u8 *w_helper_open(void) { return pass_bytes(); /*@nr*/ }
t_u8 *w_helper_again(t_u32 a) { t_u8 *p = w_get_bytes(a); helper_bytes[1] = 0U; return p; /*@nr*/ }
t_u8 *r_handed_on(t_u32 a) { return w_get_bytes(a); }
void r_handed_on_out(t_u32 a, t_u8 **out) { w_set_out(a, out); }
t_bool r_two_at_once(t_u32 a) { const t_u8 *x = w_get_bytes(a); const t_u8 *y = w_get_bytes(a + 1U); return (x[0] == y[0]) ? T_TRUE : T_FALSE; }
t_u8 *w_filled(t_u32 a) { static t_u8 buf[16]; fill(buf, a); return buf; /*@nr*/ }
t_u8 *w_read(void) { static t_u8 buf[16]; (void)read_into(buf, 16U); return buf; /*@nr*/ }
rec_t *w_alias(t_u32 a) { static rec_t r; rec_t *p = &r; p->size = a; return p; /*@nr*/ }
t_u8 *w_one_path(t_u32 a, t_u8 *mine) { static t_u8 buf[16]; if (a == 0U) { return mine; } buf[0] = (t_u8)a; return buf; /*@nr*/ }
t_u8 *w_ring(t_u32 a) { t_u32 i = ring_at; ring_at = (ring_at + 1U) & 3U; ring_bytes[i][0] = (t_u8)a; return ring_bytes[i]; /*@nr*/ }
rec_t *w_copied(const rec_t *from) { static rec_t r; r = *from; return &r; /*@nr*/ }
rec_t *w_cached(t_u32 a) { if (cached_for != a) { cached_for = a; cached.size = a; } return &cached; /*@nr*/ }
rec_t *w_locked(t_u32 a) { busy = 1U; if (busy != 0U) { inner.size = a; } busy = 0U; return &inner; /*@nr*/ }
t_u8 *w_open(void) { static t_u8 work[64]; return work; /*@nr*/ }
t_u8 *w_loop(t_u32 v) { static t_u8 text[12]; t_u32 i = 11U; text[11] = 0U; do { --i; text[i] = (t_u8)(48U + (v % 10U)); v /= 10U; } while (v > 0U); return &text[i]; /*@nr*/ }
t_u8 *w_masked(t_u32 a) { t_u8 *p = rows[row_at & 3U]; ++row_at; p[0] = (t_u8)a; return p; /*@nr*/ }
t_u8 *w_masked_local(t_u32 a) { t_u32 i; i = row_at % 4U; ++row_at; rows[i][0] = (t_u8)a; return rows[i]; /*@nr*/ }
t_u8 *w_masked_unwritten(void) { t_u32 i = row_at & 3U; ++row_at; return rows[i]; /*@nr*/ }
t_u8 *w_short_count(t_u32 a) { t_u8 *p = short_rows[short_at]; ++short_at; p[0] = (t_u8)a; return p; /*@nr*/ }
rec_t *w_marked_before(t_u32 a) { set_first = 1U; if (set_first != 0U) { set_first_rec.size = a; } return &set_first_rec; /*@nr*/ }
rec_t *w_toggled(t_u32 a) { if (toggled == 0U) { toggled_rec.size = a; toggled = 1U; } else { toggled = 0U; } return &toggled_rec; /*@nr*/ }
rec_t *w_never_marked(t_u32 a) { if (never_marked.kind == 0U) { never_marked.size = a; } return &never_marked; /*@nr*/ }
t_u32 *w_counted(void) { ++seq; return &seq; /*@nr*/ }
t_u32 *w_counted_helper(void) { bump(&seq); return &seq; /*@nr*/ }
t_u8 *w_payload(void) { static t_u8 frame[64]; return frame + 8; /*@nr*/ }
t_u8 *w_payload_element(void) { static t_u8 frame[64]; return &frame[8]; /*@nr*/ }
void *w_void(void) { static t_u8 work[64]; return work; /*@nr*/ }
rec_t *w_hashed(t_u32 key) { settings[key & 3U].size = key; return &settings[key & 3U]; /*@nr*/ }
rec_t *w_clamped(t_u32 which, t_u32 a) { if (which >= 4U) { which = 0U; } settings[which].size = a; return &settings[which]; /*@nr*/ }
rec_t *w_first_of(t_u32 i, t_u32 a) { spread_set(i, a); return &spread[0]; /*@nr*/ }
rec_t *w_set_up_again(t_u32 a) { static rec_t r; set_up_again(&r, a); return &r; /*@nr*/ }
void put_out(t_u8 **out, t_u8 *what) { *out = what; }
void w_put_out(t_u32 a, t_u8 **out) { static t_u8 b[16]; b[0] = (t_u8)a; put_out(out, b); /*@nr*/ }
t_u8 *w_again(t_u32 a) { static t_u8 b[8]; b[0] = (t_u8)a; return (a > 3U) ? w_again(a - 1U) : b; /*@nr*/ }
rec_t *w_small_late(t_u32 a) { static t_u8 at; rec_t *p = NULL; if (at < 4U) { p = &small_recs[at]; p->size = a; } ++at; return p; /*@nr*/ }
rec_t *w_small_jump(t_u32 a) { static t_u8 at; rec_t *p; if (at >= 250U) { return NULL; } p = &small_recs[at]; p->size = a; at = (t_u8)(at + 10U); return p; /*@nr*/ }
t_u8 *w_small_masked(t_u16 n) { static t_u16 at; t_u8 *p; if (n > (t_u16)(256U - (at & 255U))) { return NULL; } p = &small_arena[at & 255U]; p[0] = 0U; at = (t_u16)(at + n); return p; /*@nr*/ }
t_u8 *w_small_asked(t_u32 n) { static t_u8 at; t_u8 *p; if (at >= n) { return NULL; } p = &small_arena[at]; p[0] = 0U; at = (t_u8)(at + 1U); return p; /*@nr*/ }
t_u8 *w_small_twice(t_u16 n) { static t_u16 at; t_u8 *p; if (n > (t_u16)(256U - at)) { return NULL; } p = &small_arena[at]; p[0] = 0U; at = (t_u16)(at + n + n); return p; /*@nr*/ }
static int owner_cmp(t_u32 a, t_u32 b) { return (a == b) ? 0 : 1; }
static int same_owner(t_u32 a, t_u32 b) { return (a == b) ? 1 : 0; }
t_u8 *w_taken_beside(void) { static t_u8 b[16]; static t_u32 taken; t_u8 *p = b; if (taken == 0U) { taken = 1U; } return p; /*@nr*/ }
t_u8 *w_small_sum_else(t_u16 n) { static t_u16 at; t_u8 *p = NULL; if ((t_u32)at + n <= 256U) { p = &small_arena[at]; at = (t_u16)(at + n); } else { p = &small_arena[0]; } return p; /*@nr*/ }
slot_t *w_key_for_all(t_u32 owner) { static slot_t one; if (one.used == owner) { one.val = 1U; } return &one; /*@nr*/ }
slot_t *w_own_cmp(t_u32 owner) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (owner_cmp(owned[i].used, owner) != 0) { owned[i].val = owner; return &owned[i]; /*@nr*/ } } return NULL; }
slot_t *w_other_owner(t_u32 owner) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (owned[i].used != owner) { owned[i].val = owner; return &owned[i]; /*@nr*/ } } return NULL; }
rec_t *w_one_kind(t_u32 kind) { static rec_t only; if (kind == 1U) { only.size = kind; return &only; /*@nr*/ } return NULL; }
rec_t *w_port_default(t_u32 port) { static rec_t a; static rec_t b; switch (port) { case 0U: a.size = port; return &a; /*@nr*/ default: break; }
    b.size = port; return &b; /*@nr*/ }
rec_t *w_two_for_one(t_u32 which, t_u32 a) { t_u32 i; switch (which) { case 1U: i = 0U; break; case 2U: i = 1U; break; case 3U: i = 1U; break; default: return NULL; } picked[i].size = a; return &picked[i]; /*@nr*/ }
rec_t *w_size_class(t_u32 n, t_u32 a) { t_u32 i = 0U; if (n > 100U) { i = 1U; } picked[i].size = a; return &picked[i]; /*@nr*/ }
rec_t *w_always_first(t_u32 a) { rec_t *r = r_entry_of_number(0U); r->size = a; return r; /*@nr*/ }
rec_t *r_small_count(t_u32 a) { static t_u8 at; rec_t *p; if (at >= 4U) { return NULL; } p = &small_recs[at]; p->size = a; ++at; return p; }
rec_t *r_small_equal(t_u32 a) { static t_u8 at; rec_t *p = NULL; if (at != 4U) { p = &small_recs[at]; p->size = a; ++at; } return p; }
t_u8 *r_small_arena(t_u16 n) { static t_u16 at; t_u8 *p; if (n > (t_u16)(256U - at)) { return NULL; } p = &small_arena[at]; at = (t_u16)(at + n); return p; }
slot_t *r_owner(t_u32 owner) { t_u32 i; slot_t *s = NULL; for (i = 0U; i < 4U; ++i) { if (owned[i].used == owner) { owned[i].val = owner; s = &owned[i]; break; } if (owned[i].used == 0U) { owned[i].used = owner; owned[i].val = 0U; s = &owned[i]; break; } } return s; }
t_u8 *r_taken_late(void) { static t_u8 b[16]; static t_u32 taken; t_u8 *p = NULL; if (taken == 0U) { taken = 1U; p = b; } return p; }
slot_t *r_key_of_one(t_u32 owner) { static slot_t one; slot_t *s = NULL; if ((one.used != 0U) && (one.used == owner)) { one.val = 1U; s = &one; } return s; }
slot_t *r_own_cmp(t_u32 owner) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (owner_cmp(owned[i].used, owner) == 0) { owned[i].val = owner; return &owned[i]; } } return NULL; }
slot_t *r_own_same(t_u32 owner) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (same_owner(owned[i].used, owner)) { owned[i].val = owner; return &owned[i]; } } return NULL; }
t_u8 *r_small_sum(t_u16 n) { static t_u16 at; t_u8 *p = NULL; if ((t_u32)at + n <= 256U) { p = &small_arena[at]; at = (t_u16)(at + n); } return p; }
rec_t *r_key_beside(t_u32 key) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (key == picked_keys[i]) { picked[i].size = key; return &picked[i]; } } return NULL; }
rec_t *r_port(t_u32 port) { static rec_t a; static rec_t b; rec_t *r; switch (port) { case 0U: r = &a; break; case 1U: r = &b; break; default: return NULL; } r->size = port; return r; }
rec_t *r_port_if(t_u32 port) { static rec_t a; static rec_t b; if (port == 0U) { a.size = port; return &a; } if (port == 1U) { b.size = port; return &b; } return NULL; }
rec_t *r_port_again(t_u32 port) { rec_t *r = r_port(port); if (r != NULL) { r->kind = 1U; } return r; }
rec_t *r_translated(t_u32 which, t_u32 a) { t_u32 i; switch (which) { case 1U: i = 0U; break; case 2U: i = 1U; break; default: return NULL; } picked[i].size = a; return &picked[i]; }
t_u8 *r_masked_full(t_u32 a) { t_u8 *p; if (full_at >= 4U) { return NULL; } p = full_rows[full_at & 3U]; ++full_at; p[0] = (t_u8)a; return p; }
t_u8 *r_aligned(t_u32 n) { t_u8 *p; if (n > (252U - aligned_at)) { return NULL; } p = &aligned[aligned_at]; p[0] = 0U; aligned_at = (aligned_at + n + 3U) & ~(t_u32)3U; return p; }
void r_aligned_reset(void) { aligned_at = 0U; }
rec_t *r_was(t_u32 a) { t_u32 was = was_ready; was_ready = 1U; if (was == 0U) { was_rec.size = a; } return &was_rec; }
rec_t *r_two_words(t_u32 a) { if (words_ready == 0U) { words_rec.size = a; words_ready = 1U; } words_ready = 2U; return &words_rec; }
slot_t *r_one_field(void) { if (marked.used == 0U) { marked.used = 1U; marked.val = 0U; } return &marked; }
rec_t *r_first_call(t_u32 a) { if (once_count == 0U) { once_rec.size = a; ++once_count; } return &once_rec; }
rec_t *r_calls_counted(void) { counted_rec.size += 1U; return &counted_rec; }
rec_t *r_set_up_once(t_u32 a) { static rec_t r; set_up_once(&r, a); return &r; }
rec_t *r_taken_now(t_u32 a) { static t_u32 mark; static rec_t r; if (taken_now(&mark) == T_FALSE) { return NULL; } r.size = a; return &r; }
t_u8 *r_message(t_u32 which) { if (which >= 4U) { return NULL; } texts[which][0] = 120U; return texts[which]; }
t_u8 *r_message_local(t_u32 which) { t_u32 i = which; texts[i][0] = 120U; return texts[i]; }
rec_t *r_entry_of(const slot_t *of) { settings[of->used].size = of->val; return &settings[of->used]; }
rec_t *r_entry_next(t_u32 which) { settings[which + 1U].size = which; return &settings[which + 1U]; }
t_u8 *r_text_of(t_u32 key) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (text_keys[i] == key) { return texts[i]; } } return NULL; }
t_u8 *r_byte_at(t_u32 at) { return &arena[at]; }
const t_u8 *r_const_local(void) { static const t_u8 lut[4] = { 1U, 2U, 3U, 4U }; return lut; }
const rec_t *r_const_file(t_u32 a) { return &const_table[a & 1U]; }
const t_u32 *r_const_member(t_u32 a) { return &const_table[a & 1U].size; }
void r_const_out(t_u32 a, const rec_t **out) { *out = &const_table[a & 1U]; }
const rec_t *r_const_helper(t_u32 a) { return entry(a); }
t_bytes_t r_const_view(void) { t_bytes_t v; v.ptr = const_bytes; v.len = 4U; return v; }
const rec_t *r_const_extern(void) { return &outside_const; }
const char *r_text(t_u32 a) { return (a == 0U) ? "ok" : "err"; }
const char *r_text_table(t_u32 a) { static const char *const names[2] = { "a", "b" }; return names[a & 1U]; }
op_t r_function(t_u32 a) { return (a == 0U) ? &op_add : &op_sub; }
op_t r_function_table(t_u32 a) { static const op_t ops[2] = { &op_add, &op_sub }; return ops[a & 1U]; }
rec_t *r_one(void) { return &one; }
rec_t *r_one_set_up(t_u32 a) { if (one_ready == 0U) { one.kind = 1U; one.size = a; one_ready = 1U; } return &one; }
const rec_t *r_one_read(void) { return &one; }
t_u32 r_inside(t_u32 a) { rec_t *p = &inner; p->size = a; return p->size; }
t_u32 r_inside_helper(t_u32 a) { rec_t *p = scratch_rec(); p->size = a; return p->size; }
t_u32 r_looked_at(t_u32 a) { static t_u8 b[16]; b[0] = (t_u8)a; return look(b, 16U); }
t_u32 r_looked_at_rec(t_u32 a) { inner.size = a; return look_rec(&inner); }
t_u32 r_summed(t_u32 a) { static t_u8 b[8]; b[0] = (t_u8)a; return sum(b, 8U); }
slot_t *r_pool(t_u32 a) { t_u32 i; for (i = 0U; i < 8U; ++i) { if (pool_used[i] == 0U) { pool_used[i] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_pool_own_mark(t_u32 a) { t_u32 i; for (i = 0U; i < 8U; ++i) { slot_t *s = &pool[i]; if (s->used == 0U) { s->used = 1U; s->val = a; return s; } } return NULL; }
void r_pool_back(slot_t *s) { t_u32 i; for (i = 0U; i < 8U; ++i) { if (s == &pool[i]) { pool_used[i] = 0U; pool[i].used = 0U; return; } } }
node_t *r_list(t_u32 a) { node_t *n; t_u32 i; if (nodes_ready == 0U) { for (i = 0U; i < 7U; ++i) { nodes[i].next = &nodes[i + 1U]; } free_nodes = &nodes[0]; nodes_ready = 1U; }
    if (free_nodes == NULL) { return NULL; } n = free_nodes; free_nodes = n->next; n->next = NULL; n->val = a; return n; }
void r_list_back(node_t *n) { if (n != NULL) { n->next = free_nodes; free_nodes = n; } }
rec_t *r_entry(t_u32 which, t_u32 a) { if (which >= 4U) { return NULL; } settings[which].size = a; return &settings[which]; }
const rec_t *r_find(t_u32 key) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (settings[i].kind == key) { return &settings[i]; } } return NULL; }
t_u8 *r_arena(t_u32 n) { t_u8 *p; if (n > (256U - arena_at)) { return NULL; } p = &arena[arena_at]; p[0] = 0U; arena_at += n; return p; }
t_bool r_compared(const rec_t *p) { return (p == &inner) ? T_TRUE : T_FALSE; }
t_u8 *r_callers(t_u32 a, t_u8 *buf) { buf[0] = (t_u8)a; return buf; }
rec_t r_by_value(t_u32 a) { static rec_t r; r.kind = 1U; r.size = a; return r; }
void r_copied_out(t_u32 a, rec_t *out) { static rec_t r; r.kind = 1U; r.size = a; *out = r; }
t_u32 r_counted(void) { static t_u32 n; ++n; return n; }
ring_t *r_same_ring(void) { return &ring; }
void r_push(t_u32 a) { ring.items[ring.head & 3U].size = a; ++ring.head; }
`

// staticMemoryC99 has objects without a name.
const staticMemoryC99 = `#include "probe.h"
static rec_t *made = &(rec_t){ 1U, 0U };
static const rec_t *const made_const = &(const rec_t){ 1U, 2U };
rec_t *w_literal(t_u32 a) { made->size = a; return made; /*@nr*/ }
const rec_t *r_literal(void) { return made_const; }
box_t w_list(t_u32 a) { static t_u8 b[16]; b[0] = (t_u8)a; return (box_t){ .ptr = b, .len = 16U }; /*@nr*/ }
`

// staticMemoryC11 has one buffer for each thread, which a callback still shares.
const staticMemoryC11 = `#include "probe.h"
t_u8 *w_thread(t_u32 a) { static _Thread_local t_u8 buf[32]; buf[0] = (t_u8)a; return buf; /*@nr*/ }
t_u8 *w_generic(t_u32 a) { static t_u8 buf[32]; buf[0] = (t_u8)a; return _Generic(a, t_u32: buf, default: NULL); /*@nr*/ }
`

// staticMemoryC23 has the words of C23.
const staticMemoryC23 = `#include "probe.h"
t_u8 *w_thread23(t_u32 a) { static thread_local t_u8 buf[32] = {}; buf[0] = (t_u8)a; return buf; /*@nr*/ }
t_u8 *w_auto(t_u32 a) { static t_u8 buf[32] = {}; auto p = &buf[0]; p[0] = (t_u8)a; return p; /*@nr*/ }
const rec_t *r_constexpr(void) { static constexpr rec_t k = { 1U, 2U }; return &k; }
`

// staticMemoryGNU has the forms of the GNU dialect.
const staticMemoryGNU = `#include "probe.h"
t_u8 *w_thread_gnu(t_u32 a) { static __thread t_u8 buf[32]; buf[0] = (t_u8)a; return buf; /*@nr*/ }
t_u8 *w_block_value(t_u32 a) { return ({ static t_u8 buf[16]; buf[0] = (t_u8)a; buf; }); /*@nr*/ }
t_u8 *w_either(t_u32 a, t_u8 *mine) { static t_u8 buf[16]; buf[0] = (t_u8)a; return mine ?: buf; /*@nr*/ }
`

// staticMemoryCxx adds references, lambdas, members and the library of C++.
const staticMemoryCxx = `#include "probe.h"
#include <array>
#include <string>
struct Scratch {
    inline static t_u8 buf[32] = {};
    static t_u8 *format(t_u32 a) { buf[0] = static_cast<t_u8>(a); return buf; /*@nr*/ }
};
struct ConstTable {
    static constexpr rec_t k_rec = { 1U, 2U };
    static const rec_t *get() { return &k_rec; }
};
class Owner {
public:
    t_u8 *own(t_u32 a) { mine_[0] = static_cast<t_u8>(a); return mine_; }
    rec_t &rec() { return rec_; }
private:
    t_u8 mine_[16] = {};
    rec_t rec_ = {};
};
inline rec_t inline_rec = { 1U, 0U };
rec_t &w_ref(t_u32 a) { static rec_t r = {}; r.size = a; return r; /*@nr*/ }
const rec_t &w_const_ref(t_u32 a) { static rec_t r = {}; r.size = a; return r; /*@nr*/ }
t_u8 *w_lambda(t_u32 a) { auto fmt = [](t_u32 v) -> t_u8 * { static t_u8 buf[16] = {}; buf[0] = static_cast<t_u8>(v); return buf; }; return fmt(a); /*@nr*/ }
t_u8 *(*w_lambda_out())(t_u32) { return [](t_u32 v) -> t_u8 * { static t_u8 buf[16] = {}; buf[0] = static_cast<t_u8>(v); return buf; /*@nr*/ }; }
void w_out_ref(t_u32 a, t_u8 *&out) { static t_u8 buf[16] = {}; buf[0] = static_cast<t_u8>(a); out = buf; /*@nr*/ }
t_u8 *w_thread_cxx(t_u32 a) { thread_local t_u8 buf[32] = {}; buf[0] = static_cast<t_u8>(a); return buf; /*@nr*/ }
rec_t *w_inline(t_u32 a) { inline_rec.size = a; return &inline_rec; /*@nr*/ }
const std::string &w_string(t_u32 a) { static std::string s; s = std::to_string(a); return s; /*@nr*/ }
const char *w_c_str(t_u32 a) { static std::string s; s = std::to_string(a); return s.c_str(); /*@nr*/ }
const std::array<t_u8, 4> &w_std_array(t_u32 a) { static std::array<t_u8, 4> b = {}; b[0] = static_cast<t_u8>(a); return b; /*@nr*/ }
const rec_t &r_const_ref(t_u32 a) { static const rec_t t[2] = { { 1U, 2U }, { 3U, 4U } }; return t[a & 1U]; }
const rec_t *r_constexpr() { static constexpr rec_t k = { 1U, 2U }; return &k; }
Owner &r_instance() { static Owner it; return it; }
const std::string &r_name() { static const std::string s = "name"; return s; }
std::string r_string(t_u32 a) { static std::string s; s = std::to_string(a); return s; }
const char *r_lambda(t_u32 a) { auto tag = [](t_u32 v) -> const char * { static const char zero[2] = "0"; return (v == 0U) ? zero : "nz"; }; return tag(a); }
`

// staticMemoryCxx20 has a variable that is set early and changes later.
const staticMemoryCxx20 = `#include "probe.h"
constinit rec_t set_early = { 1U, 0U };
rec_t *w_constinit(t_u32 a) { set_early.size = a; return &set_early; /*@nr*/ }
`

// TestNonreentrant runs T-L1-NONREENTRANT (CP 9.18) in each language tier: a
// call and the address of every function of the table, with right twins, and the
// ways in which a function hands out static memory. The functions that take
// memory from the heap go the same way (T-L1-NO-MALLOC).
func TestNonreentrant(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	calls := hiddenCalls(t)
	c, cxx := []string{staticMemoryC89}, []string{staticMemoryCxx}
	c99 := append(c[:1:1], staticMemoryC99)
	c11 := append(c99[:2:2], staticMemoryC11)
	for _, tier := range []struct {
		compliance, std string
		sources         []string
	}{
		{contract.CompliancePortable, "c89", c},
		{contract.ComplianceC99Strict, "c99", c99},
		{contract.ComplianceC11Strict, "c11", c11},
		{contract.ComplianceC17Strict, "c17", c11},
		{contract.ComplianceC23Strict, "c23", append(c11[:3:3], staticMemoryC23)},
		{contract.ComplianceGNU11Linux, "gnu11", append(c11[:3:3], staticMemoryGNU)},
		{contract.ComplianceCxx17Strict, "c++17", cxx},
		{contract.ComplianceCxx20Strict, "c++20", append(cxx[:1:1], staticMemoryCxx20)},
		{contract.ComplianceCxx23Strict, "c++23", append(cxx[:1:1], staticMemoryCxx20)},
	} {
		t.Run(tier.compliance, func(t *testing.T) {
			t.Parallel()
			release := acquireProcessSlot(t)
			defer release()
			own := reentrantOwnC
			if strings.HasPrefix(tier.std, "c++") {
				own = reentrantOwnCxx
			}
			for _, source := range append(tier.sources[:len(tier.sources):len(tier.sources)], own) {
				staticMemoryFindings(t, image, tier.compliance, tier.std, source)
			}
			hiddenStateFindings(t, image, tier.compliance, tier.std, calls)
			allocatorFindings(t, image, tier.compliance, tier.std)
		})
	}
}

// allocatorCalls uses each function of diag.Replacements that takes memory from
// the heap or gives it back: name|header or -declaration|call.
const allocatorCalls = `malloc|stdlib.h|malloc(4U)
calloc|stdlib.h|calloc(1U, 4U)
realloc|stdlib.h|realloc(v, 4U)
free|stdlib.h|free(v)
alloca|alloca.h|alloca(4U)
__builtin_alloca|stdlib.h|__builtin_alloca(4U)
aligned_alloc|stdlib.h|aligned_alloc(8U, 8U)
strdup|string.h|strdup(cs)
strndup|string.h|strndup(cs, 4U)
wcsdup|wchar.h|wcsdup(w)
reallocarray|stdlib.h|reallocarray(v, 2U, 4U)
posix_memalign|stdlib.h|posix_memalign((void **)v, 8U, 8U)
memalign|malloc.h|memalign(8U, 8U)
valloc|malloc.h|valloc(8U)
pvalloc|malloc.h|pvalloc(8U)
free_sized|-void free_sized(void *a, size_t n)|free_sized(v, 4U)
free_aligned_sized|-void free_aligned_sized(void *a, size_t to, size_t n)|free_aligned_sized(v, 8U, 8U)
asprintf|stdio.h|asprintf(av, "%d", n)
vasprintf|stdio.h|vasprintf(av, cs, *(va_list *)v)
open_memstream|stdio.h|open_memstream(av, (size_t *)v)
open_wmemstream|wchar.h|open_wmemstream((wchar_t **)v, (size_t *)v)
getline|stdio.h|getline(av, (size_t *)v, (FILE *)v)
getdelim|stdio.h|getdelim(av, (size_t *)v, 58, (FILE *)v)
tempnam|stdio.h|tempnam(cs, cs)
`

// ownAllocatorsC and Cxx have functions of a user with such names.
const ownAllocatorsC = `#include "probe.h"
static t_u32 getline(t_u32 *at) { *at += 1U; return *at; }
extern t_u32 valloc(t_u32 a);
t_u32 valloc(t_u32 a) { return a + 1U; }
t_u32 own_use(t_u32 *at) { return getline(at) + valloc(2U); }
`

const ownAllocatorsCxx = `#include "probe.h"
#include <sstream>
#include <string>
namespace mine { static t_u32 valloc(t_u32 a) { return a + 1U; } }
t_u32 own_use(std::istringstream &from) { std::string line; (void)std::getline(from, line); return mine::valloc(2U); }
`

// allocatorFindings wants T-L1-NO-MALLOC once for each call and each address.
func allocatorFindings(t *testing.T, image, compliance, std string) {
	t.Helper()
	lines := []string{`#include "probe.h"`, "#include <alloca.h>", "#include <malloc.h>", "#include <stdarg.h>", "#include <stdio.h>",
		"#include <stdlib.h>", "#include <string.h>", "#include <wchar.h>"}
	open, end := "", ""
	if strings.HasPrefix(std, "c++") {
		open, end = `extern "C" { `, " }"
	}
	have := map[string]bool{}
	want := map[int]string{}
	lines = append(lines, "typedef void (*any_t)(void);", "extern void keep(any_t f);")
	for _, line := range strings.Split(strings.TrimSpace(allocatorCalls), "\n") {
		part := strings.Split(line, "|")
		have[part[0]] = true
		if decl, byHand := strings.CutPrefix(part[1], "-"); byHand {
			lines = append(lines, open+"extern "+decl+";"+end)
		}
		lines = append(lines, fmt.Sprintf("void use_%s(%s) { %s", part[0], hiddenStateArgs, hiddenStateVoid), "    (void)"+part[2]+"; }")
		want[len(lines)] = part[0]
		if !strings.Contains(part[0], "alloca") || part[0] == "aligned_alloc" { // alloca() is a macro
			lines = append(lines, fmt.Sprintf("void hand_%s(void) { keep((any_t)&%s); }", part[0], part[0]))
			want[len(lines)] = part[0]
		}
	}
	for _, row := range diag.ReplacementsForRule("T-L1-NO-MALLOC") {
		if !have[row.Banned] {
			t.Errorf("%s has a row in diag.Replacements and no example here", row.Banned)
		}
	}
	count := func(source string) map[int]int {
		out := map[int]int{}
		for _, d := range lintProbe(t, image, compliance, std, "pure", staticMemoryHeader, source) {
			if d.RuleID == "T-L1-NO-MALLOC" {
				out[d.Line]++
			}
		}
		return out
	}
	found := count(strings.Join(lines, "\n") + "\n")
	for line, name := range want {
		if found[line] != 1 {
			t.Errorf("%s: %d findings of T-L1-NO-MALLOC, want one\n%s", name, found[line], lines[line-1])
		}
	}
	own := ownAllocatorsC
	if open != "" {
		own = ownAllocatorsCxx
	}
	for line := range count(own) {
		t.Errorf("a function of the user is refused:\n%s", strings.Split(own, "\n")[line-1])
	}
}

func staticMemoryFindings(t *testing.T, image, compliance, std, source string) {
	t.Helper()
	lines := strings.Split(source, "\n")
	seen := map[int]int{}
	for _, d := range lintProbe(t, image, compliance, std, "concurrent", staticMemoryHeader, source) {
		if d.RuleID == diag.NonreentrantRuleID {
			seen[d.Line]++
			if !strings.Contains(lines[d.Line-1], "/*@nr*/") {
				t.Errorf("right code is refused: %s\n%s", d.Message, lines[d.Line-1])
			}
		}
	}
	for i, line := range lines {
		if strings.Contains(line, "/*@nr*/") && seen[i+1] != 1 {
			t.Errorf("%d findings, want one:\n%s", seen[i+1], line)
		}
	}
}

// hiddenStateFindings wants one rule, and no more, to refuse each use.
func hiddenStateFindings(t *testing.T, image, compliance, std string, calls []hiddenCall) {
	t.Helper()
	source, want := hiddenStateSource(calls, std)
	lines := strings.Split(source, "\n")
	refused := map[int]map[string]bool{}
	for _, d := range lintProbe(t, image, compliance, std, "pure", staticMemoryHeader, source) {
		name, wanted := want[d.Line]
		switch d.RuleID {
		case diag.NonreentrantRuleID:
			if !wanted {
				t.Errorf("right code is refused: %s\n%s", d.Message, lines[d.Line-1])
			}
			if row, _ := diag.LookupHiddenState(name); wanted && d.Hint != row.Hint() {
				t.Errorf("%s: the hint is %q, the table says %q", name, d.Hint, row.Hint())
			}
		case "T-L1-BANNED-LIBC", "T-M25-OS-CONFINE":
			if !wanted || !strings.Contains(d.Message, "'"+name+"'") {
				continue
			}
		default:
			continue
		}
		if refused[d.Line] == nil {
			refused[d.Line] = map[string]bool{}
		}
		refused[d.Line][d.RuleID] = true
	}
	for line, name := range want {
		if len(refused[line]) != 1 {
			t.Errorf("%s: refused by %v, want one rule\n%s", name, refused[line], lines[line-1])
		}
	}
}

// nullState has calls that keep a hidden state only for a null pointer. It comes
// in a variable, as one side of ?:, or in a parameter that was just tested. The
// functions whose name begins with r pass a state of their own, or one that the
// caller chose.
const nullState = `#include <stddef.h>
#include <string.h>
#include <wchar.h>
extern int log_it(void);
extern mbstate_t *next_state(void);
extern void give(mbstate_t **p);
int w_null_const(const char *s, size_t n) { return (int)mbrlen(s, n, NULL); }
int w_null_var(const char *s, size_t n) { mbstate_t *p = NULL; return (int)mbrlen(s, n, p); }
int w_null_later(const char *s, size_t n) { mbstate_t *p; p = 0; return (int)mbrlen(s, n, p); }
int w_null_param(const char *s, size_t n, mbstate_t *p) { if (p == NULL) { return (int)mbrlen(s, n, p); } return 0; }
int w_null_param_not(const char *s, size_t n, mbstate_t *p) { if (!p) { (void)log_it(); } return (int)mbrlen(s, n, p); }
int w_null_either(const char *s, size_t n, mbstate_t *p, int own) { return (int)mbrlen(s, n, (own != 0) ? p : NULL); }
int w_null_some(const char *s, size_t n, int own) { mbstate_t st; mbstate_t *p = NULL; memset(&st, 0, sizeof(st)); if (own != 0) { p = &st; } return (int)mbrlen(s, n, p); }
int w_null_copy(const char *s, size_t n) { mbstate_t *p = NULL; mbstate_t *q = p; return (int)mbrlen(s, n, q); }
int w_null_pair(const char *s, size_t n) { mbstate_t *p = NULL, *q = p; return (int)mbrlen(s, n, q); }
int w_null_three(const char *s, size_t n) { mbstate_t *p = NULL, *q = p, *r = q; return (int)mbrlen(s, n, r); }
int r_null_pair(const char *s, size_t n) { mbstate_t st = {0}, *p = &st, *q = p; return (int)mbrlen(s, n, q); }
int w_null_nullptr(const char *s, size_t n) { mbstate_t *p = (mbstate_t *)0; size_t got = mbrlen(s, n, p), more = got + 1U; return (int)more; }
int w_null_cast(const char *s, size_t n) { void *v = NULL; return (int)mbrlen(s, n, (mbstate_t *)v); }
int w_null_loop(const char *s, size_t n) { mbstate_t st; mbstate_t *p = &st; size_t sum = 0U; int i; memset(&st, 0, sizeof(st)); for (i = 0; i < 3; ++i) { sum += mbrlen(s, n, p); p = NULL; } return (int)sum; }
int w_null_in_cond(const char *s, size_t n, mbstate_t *p) { if ((p == NULL) && (mbrlen(s, n, p) > 0U)) { return 1; } return 0; }
int r_null_own(const char *s, size_t n) { mbstate_t st; mbstate_t *p = &st; memset(&st, 0, sizeof(st)); return (int)mbrlen(s, n, p); }
int r_null_param(const char *s, size_t n, mbstate_t *p) { return (int)mbrlen(s, n, p); }
int r_null_param_yes(const char *s, size_t n, mbstate_t *p) { if (p != NULL) { return (int)mbrlen(s, n, p); } return 0; }
int r_null_param_back(const char *s, size_t n, mbstate_t *p) { if (p == NULL) { return 0; } return (int)mbrlen(s, n, p); }
int r_null_default(const char *s, size_t n, mbstate_t *p) { mbstate_t st; memset(&st, 0, sizeof(st)); if (p == NULL) { p = &st; } return (int)mbrlen(s, n, p); }
int r_null_either(const char *s, size_t n, mbstate_t *p) { mbstate_t st; memset(&st, 0, sizeof(st)); return (int)mbrlen(s, n, (p != NULL) ? p : &st); }
int r_null_set(const char *s, size_t n, int which) { mbstate_t a; mbstate_t b; mbstate_t *p = NULL; memset(&a, 0, sizeof(a)); memset(&b, 0, sizeof(b)); if (which != 0) { p = &a; } else { p = &b; } return (int)mbrlen(s, n, p); }
int r_null_search(const char *s, size_t n) { mbstate_t *p = NULL; while (p == NULL) { p = next_state(); } return (int)mbrlen(s, n, p); }
int r_null_search_in(const char *s, size_t n) { mbstate_t *p = NULL; while ((p = next_state()) == NULL) { (void)log_it(); } return (int)mbrlen(s, n, p); }
int r_null_given(const char *s, size_t n) { mbstate_t *p = NULL; give(&p); return (int)mbrlen(s, n, p); }
int r_null_in_cond(const char *s, size_t n, mbstate_t *p) { if ((p != NULL) && (mbrlen(s, n, p) > 0U)) { return 1; } return 0; }
`

// TestHiddenStateNull wants a finding where a null pointer gets into the call,
// however it comes there.
func TestHiddenStateNull(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	for compliance, std := range map[string]string{
		contract.ComplianceC99Strict:   "c99",
		contract.ComplianceC11Strict:   "c11",
		contract.ComplianceC17Strict:   "c17",
		contract.ComplianceC23Strict:   "c23",
		contract.ComplianceGNU11Linux:  "gnu11",
		contract.ComplianceCxx17Strict: "c++17",
		contract.ComplianceCxx20Strict: "c++20",
		contract.ComplianceCxx23Strict: "c++23",
	} {
		t.Run(compliance, func(t *testing.T) {
			t.Parallel()
			release := acquireProcessSlot(t)
			defer release()
			entryFindings(t, image, compliance, std, nullState)
		})
	}
}

// TestHiddenStateOwner (CP 9.18): a function that the code declares by hand is
// the system's when no file of the slice defines it.
func TestHiddenStateOwner(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	const header = "#ifndef PROBE_H\n#define PROBE_H\n#include \"tartarus.h\"\nextern t_i32 random(void);\nextern t_i32 getline(t_i32 *at);\n#endif\n"
	const calls = "#include \"probe.h\"\nt_i32 use(t_i32 *at) { return random() + getline(at); }\n"
	const defined = "#include \"probe.h\"\nt_i32 random(void) { return 4; }\nt_i32 getline(t_i32 *at) { *at += 1; return *at; }\n"
	const hidden = "static int random(int v) { return v + 1; }\nstatic int getline(int v) { return v + 2; }\nextern int other(int v);\nint other(int v) { return random(v) + getline(v); }\n"
	for _, tier := range []struct{ compliance, std string }{{contract.CompliancePortable, "c89"}, {contract.ComplianceGNU11Linux, "gnu11"}} {
		for _, one := range []struct {
			files map[string]string
			want  int
		}{
			{map[string]string{"probe.h": header, "probe.c": calls}, 2},
			{map[string]string{"probe.h": header, "probe.c": calls, "other.c": defined}, 0},
			{map[string]string{"probe.h": header, "probe.c": calls, "other.c": hidden}, 2},
			{map[string]string{"probe.h": header, "probe.c": calls, "test_probe.c": defined}, 2}, // the program itself has no such function
		} {
			ds, stderr := lintFiles(t, image, tier.compliance, tier.std, "pure", one.files)
			got := 0
			for _, d := range ds {
				if d.RuleID == diag.NonreentrantRuleID || d.RuleID == "T-L1-NO-MALLOC" {
					got++
				}
			}
			if got != one.want {
				t.Errorf("%s, %d files: %d findings, want %d\n%s", tier.compliance, len(one.files), got, one.want, stderr)
			}
		}
	}
}

// TestHiddenFill (CP 9.18): whether a function writes to the static memory that
// it gets is decided by its own file.
func TestHiddenFill(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	const header = `#ifndef PROBE_H
#define PROBE_H
#include "tartarus.h"
typedef struct { t_u32 kind; t_u32 size; } rec_t;
extern void snapshot(rec_t *p);
extern void hand_on(rec_t *p);
extern void note(rec_t *p, t_u32 a);
extern t_u32 sum(t_u8 *p, t_u32 n);
#endif
`
	const calls = `#include "probe.h"
rec_t *w_snapshot(void) { static rec_t r; snapshot(&r); return &r; }
rec_t *w_handed_on(void) { static rec_t r; hand_on(&r); return &r; }
rec_t *r_noted(t_u32 a) { static rec_t r; note(&r, a); return &r; }
const t_u8 *r_summed(void) { static t_u8 b[4]; (void)sum(b, 4U); return b; }
`
	const defined = `#include "probe.h"
void snapshot(rec_t *p) { p->kind = 1U; p->size = 2U; }
void hand_on(rec_t *p) { snapshot(p); }
void note(rec_t *p, t_u32 a) { if (p->kind == a) { ++p->size; } }
t_u32 sum(t_u8 *p, t_u32 n) { t_u32 i; t_u32 s = 0U; for (i = 0U; i < n; ++i) { s += (t_u32)p[i]; } return s; }
`
	for _, one := range []struct {
		files map[string]string
		want  []int
	}{
		{map[string]string{"probe.h": header, "probe.c": calls, "other.c": defined}, []int{2, 3}},
		{map[string]string{"probe.h": header, "probe.c": calls}, []int{4, 5}}, // nobody knows: what gets bytes or a value is taken to write
	} {
		ds, stderr := lintFiles(t, image, contract.CompliancePortable, "c89", "concurrent", one.files)
		var got []int
		for _, d := range ds {
			if d.RuleID == diag.NonreentrantRuleID {
				got = append(got, d.Line)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, one.want) {
			t.Errorf("%d files: findings on lines %v, want %v\n%s", len(one.files), got, one.want, stderr)
		}
	}
}

// TestLintUnknownAuto (CP 9.18): a variable whose type nobody can work out is an
// error of the compiler, not the end of the lint.
func TestLintUnknownAuto(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	for _, tier := range []struct{ compliance, std, file string }{
		{contract.ComplianceC23Strict, "c23", "probe.c"},
		{contract.ComplianceCxx17Strict, "c++17", "probe.cpp"},
		{contract.ComplianceCxx23Strict, "c++23", "probe.cpp"},
	} {
		ds, stderr := lintFiles(t, image, tier.compliance, tier.std, "pure", map[string]string{
			tier.file: "int one(void);\nint one(void) { auto f = missing; (void)f; return 0; }\n"})
		if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
			return d.RuleID == "T-LINT-COMPILE" && strings.Contains(d.Message, "missing")
		}) {
			t.Errorf("%s: no finding names the unknown word: %v\n%s", tier.compliance, ds, stderr)
		}
	}
}

// lintProbe lints one example with a header beside it.
func lintProbe(t *testing.T, image, compliance, std, mode, header, source string) []diag.Diagnostic {
	t.Helper()
	name := "probe.c"
	if strings.HasPrefix(std, "c++") {
		name = "probe.cpp"
	}
	ds, stderr := lintFiles(t, image, compliance, std, mode, map[string]string{name: source, "probe.h": header})
	if strings.Contains(stderr, "Error while processing") {
		t.Fatalf("the examples do not compile: %s", stderr)
	}
	for _, d := range ds {
		if d.RuleID == "T-LINT-COMPILE" || d.RuleID == "T-LINT-ERROR" {
			t.Fatalf("%s: %s", d.RuleID, d.Message)
		}
	}
	return ds
}

// lintFiles lints every file that is no header.
func lintFiles(t *testing.T, image, compliance, std, mode string, files map[string]string) (ds []diag.Diagnostic, stderr string) {
	t.Helper()
	dir := t.TempDir()
	args := []string{"tartarus-lint", "--mode=" + mode, "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=" + compliance}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(file, ".h") {
			args = append(args, "/workspace/src/"+file)
		}
		if strings.HasPrefix(file, "test_") {
			args = append(args, "--test-file=/workspace/src/"+file)
		}
	}
	args = append(args, "--", "-std="+std, "-I/opt/tartarus/include/lanes/analysis", "-I/opt/tartarus/include", "-D_GNU_SOURCE")
	out, raw, runErr := runTool(t, 5*time.Minute, image, dir, args...)
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, raw)
	}
	return ds, string(raw)
}
