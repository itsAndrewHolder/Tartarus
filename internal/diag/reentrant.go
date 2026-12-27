package diag

import (
	"fmt"
	"strings"
)

// NonreentrantRuleID is the rule for functions with hidden state (CP 9.18).
const NonreentrantRuleID = "T-L1-NONREENTRANT"

// What a function of the system keeps between two calls.
const (
	KeepsResult  = "RESULT"  // its result, in memory of its own
	KeepsPlace   = "PLACE"   // where it was, for all callers together
	KeepsSetting = "SETTING" // a setting of the whole program
)

// HiddenState is one function of C, POSIX or the C library of Linux that keeps
// state its caller does not see. ReentrantAlternative is a column of its own
// (Andrew, 2026-12-27): it names the form that works in the caller's memory, or
// gives one rule of use. The table of Replacements stays as strict as it was: a
// name with a row there takes the core/ function or the mechanism from it.
//
// Core names a core/ function where one can stand in and Replacements has no
// row. Planned names the checkpoint that builds one. That list only shrinks:
// the card that lands takes its names off it and fills in Core.
type HiddenState struct {
	Name                 string
	Header               string
	Keeps                string
	NullArg              int // the state is hidden only when this argument is null; Always otherwise
	ReentrantAlternative string
	Core                 *Replacement
	Planned              string
}

// Always is the NullArg of a function that keeps hidden state in every call.
const Always = -1

var (
	corePrng = &Replacement{ReplacementSymbol: "t_prng_u32", Slice: "core/t_prng", Header: "core/t_prng/t_prng.h"}
	coreSeed = &Replacement{ReplacementSymbol: "t_prng_seed", Slice: "core/t_prng", Header: "core/t_prng/t_prng.h"}
	coreOpt  = &Replacement{ReplacementSymbol: "t_opt_next", Slice: "core/t_opt", Header: "core/t_opt/t_opt.h"}
	coreMap  = &Replacement{ReplacementSymbol: "t_map_init", Slice: "core/t_map", Header: "core/t_map/t_map.h"}
	corePut  = &Replacement{ReplacementSymbol: "t_map_put", Slice: "core/t_map", Header: "core/t_map/t_map.h"}
	coreNone = &Replacement{ReplacementSymbol: "t_map_clear", Slice: "core/t_map", Header: "core/t_map/t_map.h"}
)

const (
	altPrng     = "Keep the state of the generator in an object of the caller."
	altWalk     = "Walk the list in one place at program start and copy what you need; nobody else may walk it meanwhile."
	altOldAlias = "Read the file yourself, or walk it in one place and copy what you need."
	altNet      = "Call getaddrinfo() or getnameinfo(), which give each caller a result of its own."
	altService  = "Call getaddrinfo() with the name of the service, or copy the entry before anything else looks one up."
	altEnv      = "Pass the value as a parameter; where a child process needs it, set the environment once, before other threads start."
	altState    = "Pass a state object of your own, zeroed before the first call."
	altGamma    = "Call the form with _r, which gives the sign through a pointer."
	altLogin    = "Copy the record before the next call, and let one thread do it."
	altDbm      = "Copy the key or the value before the next call on the same database."
	altHash     = "Call the form with _r and a table of your own."
	altFormat   = "Call the form with _r, or format into a buffer of your own."
	altCrypt    = "Call crypt_r() with a data object of your own."
	altCipher   = "The cipher behind it is broken. Use one that takes its key from an object of the caller."
	altTime     = "Keep time as a count; for a calendar in the memory of the caller there is the form with _r."
)

// HiddenStates is the single table of functions with hidden state. The lint
// reads it through tools/tartarus-lint/src/hidden_state_gen.h, and the check of
// interrupt handlers (CP 9.23) reads it too. It holds the functions that POSIX
// does not call safe for threads, the generators, and the conversions that keep
// their state in the library when they get a null pointer. Forms that work only
// in the memory of the caller (strtok_r, rand_r, erand48, gcvt, getsubopt),
// streams or handles that the caller owns (getc_unlocked), and conversions that
// start afresh in every call (mbstowcs, wcstombs) do not belong here. Nor do
// settings that a program makes once at its start (umask, chdir, atexit).
var HiddenStates = []HiddenState{
	// Text, numbers and time of C
	{Name: "strtok", Header: "string.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call strtok_r() with a position of your own."},
	{Name: "strerror", Header: "string.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Keep a const table of the errors you handle, or call strerror_r() with a buffer of your own."},
	{Name: "strerror_l", Header: "string.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Copy the text before the next call on the same thread."},
	{Name: "strsignal", Header: "string.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Keep a const table of the names of the signals you handle."},
	{Name: "asctime", Header: "time.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altTime},
	{Name: "ctime", Header: "time.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altTime},
	{Name: "gmtime", Header: "time.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altTime},
	{Name: "localtime", Header: "time.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altTime},
	{Name: "getdate", Header: "time.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getdate_r() with a record of your own."},
	{Name: "rand", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altPrng},
	{Name: "srand", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng},
	{Name: "tmpnam", Header: "stdio.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Create and open the file in one step, with mkstemp() of <stdlib.h> and a name in a buffer of your own."},
	{Name: "getenv", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Read the environment once at program start and copy the value."},
	{Name: "setlocale", Header: "locale.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: "Pass a locale_t of your own to the forms with _l."},
	{Name: "std::locale::global", Header: "locale", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: "Pass a locale object of your own to the stream or the function that needs it."},
	{Name: "localeconv", Header: "locale.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call nl_langinfo_l() of <langinfo.h> with a locale of your own and copy each text."},
	{Name: "nl_langinfo", Header: "langinfo.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call nl_langinfo_l() with a locale of your own and copy the text."},
	{Name: "catgets", Header: "nl_types.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Copy the message before the next call on the same catalogue."},
	{Name: "mblen", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call mbrlen() of <wchar.h> with a state object of your own."},
	{Name: "mbtowc", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call mbrtowc() of <wchar.h> with a state object of your own."},
	{Name: "wctomb", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call wcrtomb() of <wchar.h> with a state object of your own."},
	{Name: "mbrlen", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 2, ReentrantAlternative: altState},
	{Name: "mbrtowc", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "wcrtomb", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 2, ReentrantAlternative: altState},
	{Name: "mbsrtowcs", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "wcsrtombs", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "mbsnrtowcs", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 4, ReentrantAlternative: altState},
	{Name: "wcsnrtombs", Header: "wchar.h", Keeps: KeepsPlace, NullArg: 4, ReentrantAlternative: altState},
	{Name: "mbrtoc8", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "mbrtoc16", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "mbrtoc32", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 3, ReentrantAlternative: altState},
	{Name: "c8rtomb", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 2, ReentrantAlternative: altState},
	{Name: "c16rtomb", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 2, ReentrantAlternative: altState},
	{Name: "c32rtomb", Header: "uchar.h", Keeps: KeepsPlace, NullArg: 2, ReentrantAlternative: altState},
	{Name: "lgamma", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "lgammaf", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "lgammal", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "gamma", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "gammaf", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "gammal", Header: "math.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altGamma},
	{Name: "ecvt", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altFormat},
	{Name: "fcvt", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altFormat},
	{Name: "qecvt", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altFormat},
	{Name: "qfcvt", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altFormat},
	{Name: "l64a", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Write the digits into a buffer of your own."},

	// Generators
	{Name: "random", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altPrng, Core: corePrng},
	{Name: "srandom", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},
	{Name: "initstate", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},
	{Name: "setstate", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},
	{Name: "drand48", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altPrng, Core: corePrng},
	{Name: "lrand48", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altPrng, Core: corePrng},
	{Name: "mrand48", Header: "stdlib.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altPrng, Core: corePrng},
	{Name: "srand48", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},
	{Name: "seed48", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},
	{Name: "lcong48", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altPrng, Core: coreSeed},

	// The environment, options, paths, tables and messages
	{Name: "setenv", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altEnv},
	{Name: "unsetenv", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altEnv},
	{Name: "putenv", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altEnv},
	{Name: "clearenv", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altEnv},
	{Name: "getopt", Header: "unistd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Keep the position in the arguments in an object of your own.", Core: coreOpt},
	{Name: "getopt_long", Header: "getopt.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Keep the position in the arguments in an object of your own.", Core: coreOpt},
	{Name: "getopt_long_only", Header: "getopt.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Keep the position in the arguments in an object of your own.", Core: coreOpt},
	{Name: "basename", Header: "libgen.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Look for the last '/' and keep a pointer and a length into the path."},
	{Name: "dirname", Header: "libgen.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Look for the last '/' and keep a pointer and a length into the path."},
	{Name: "hcreate", Header: "search.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altHash, Core: coreMap},
	{Name: "hsearch", Header: "search.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altHash, Core: corePut},
	{Name: "hdestroy", Header: "search.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altHash, Core: coreNone},
	{Name: "dlerror", Header: "dlfcn.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Read it once, right after the call that failed and on the same thread, and copy the text."},
	{Name: "re_comp", Header: "regex.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call regcomp() with a pattern object of your own."},
	{Name: "re_exec", Header: "regex.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call regexec() with a pattern object of your own."},
	{Name: "crypt", Header: "crypt.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altCrypt},
	{Name: "encrypt", Header: "unistd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altCipher},
	{Name: "setkey", Header: "stdlib.h", Keeps: KeepsSetting, NullArg: Always, ReentrantAlternative: altCipher},

	// Folders, terminals and the login
	{Name: "readdir", Header: "dirent.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Give each folder stream one owner, and copy the name before the next readdir().", Planned: "9.24"},
	{Name: "readdir64", Header: "dirent.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Give each folder stream one owner, and copy the name before the next readdir64().", Planned: "9.24"},
	{Name: "ttyname", Header: "unistd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call ttyname_r() with a buffer of your own."},
	{Name: "ptsname", Header: "stdlib.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call ptsname_r() with a buffer of your own."},
	{Name: "ctermid", Header: "stdio.h", Keeps: KeepsResult, NullArg: 0, ReentrantAlternative: "Pass a buffer of your own with L_ctermid bytes."},
	{Name: "cuserid", Header: "stdio.h", Keeps: KeepsResult, NullArg: 0, ReentrantAlternative: "Pass a buffer of your own with L_cuserid bytes."},
	{Name: "getpass", Header: "unistd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Turn the echo of the terminal off, read into a buffer of your own, and wipe it after use."},
	{Name: "getlogin", Header: "unistd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getlogin_r() with a buffer of your own.", Planned: "9.25"},
	{Name: "getusershell", Header: "unistd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "setusershell", Header: "unistd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "endusershell", Header: "unistd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},

	// Users and groups
	{Name: "getpwnam", Header: "pwd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getpwnam_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getpwuid", Header: "pwd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getpwuid_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getpwent", Header: "pwd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "setpwent", Header: "pwd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "endpwent", Header: "pwd.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "fgetpwent", Header: "pwd.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call fgetpwent_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getgrnam", Header: "grp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getgrnam_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getgrgid", Header: "grp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getgrgid_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getgrent", Header: "grp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "setgrent", Header: "grp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "endgrent", Header: "grp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk, Planned: "9.25"},
	{Name: "fgetgrent", Header: "grp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call fgetgrent_r() with a record and a buffer of your own.", Planned: "9.25"},
	{Name: "getspnam", Header: "shadow.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getspnam_r() with a record and a buffer of your own."},
	{Name: "getspent", Header: "shadow.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setspent", Header: "shadow.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endspent", Header: "shadow.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "fgetspent", Header: "shadow.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call fgetspent_r() with a record and a buffer of your own."},
	{Name: "sgetspent", Header: "shadow.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call sgetspent_r() with a record and a buffer of your own."},
	{Name: "getnetgrent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setnetgrent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endnetgrent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getutxent", Header: "utmpx.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "getutxid", Header: "utmpx.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "getutxline", Header: "utmpx.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "pututxline", Header: "utmpx.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "setutxent", Header: "utmpx.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "endutxent", Header: "utmpx.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "getutent", Header: "utmp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: "Call getutent_r() with a record of your own, and from one place only: the file has one position for the whole program."},
	{Name: "getutid", Header: "utmp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getutid_r() with a record of your own."},
	{Name: "getutline", Header: "utmp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getutline_r() with a record of your own."},
	{Name: "pututline", Header: "utmp.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "setutent", Header: "utmp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altLogin},
	{Name: "endutent", Header: "utmp.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altLogin},

	// The network
	{Name: "inet_ntoa", Header: "arpa/inet.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call inet_ntop() with a buffer of your own.", Planned: "9.26"},
	{Name: "ether_ntoa", Header: "netinet/ether.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call ether_ntoa_r() with a buffer of your own.", Planned: "9.26"},
	{Name: "ether_aton", Header: "netinet/ether.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call ether_aton_r() with an address object of your own.", Planned: "9.26"},
	{Name: "gethostbyname", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altNet},
	{Name: "gethostbyname2", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altNet},
	{Name: "gethostbyaddr", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altNet},
	{Name: "gethostent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "sethostent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endhostent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getnetbyname", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getnetbyname_r() with a record and a buffer of your own."},
	{Name: "getnetbyaddr", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getnetbyaddr_r() with a record and a buffer of your own."},
	{Name: "getnetent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setnetent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endnetent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getprotobyname", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Use the IPPROTO_ constant, or call getprotobyname_r() with a buffer of your own."},
	{Name: "getprotobynumber", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getprotobynumber_r() with a record and a buffer of your own."},
	{Name: "getprotoent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setprotoent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endprotoent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getservbyname", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altService},
	{Name: "getservbyport", Header: "netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getservbyport_r() with a record and a buffer of your own."},
	{Name: "getservent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setservent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endservent", Header: "netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getrpcbyname", Header: "rpc/netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getrpcbyname_r() with a record and a buffer of your own."},
	{Name: "getrpcbynumber", Header: "rpc/netdb.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getrpcbynumber_r() with a record and a buffer of your own."},
	{Name: "getrpcent", Header: "rpc/netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setrpcent", Header: "rpc/netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endrpcent", Header: "rpc/netdb.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "getaliasbyname", Header: "aliases.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getaliasbyname_r() with a record and a buffer of your own."},
	{Name: "getaliasent", Header: "aliases.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "setaliasent", Header: "aliases.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},
	{Name: "endaliasent", Header: "aliases.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altWalk},

	// Mounted disks, terminals of old systems and the small databases
	{Name: "getmntent", Header: "mntent.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: "Call getmntent_r() with a record and a buffer of your own."},
	{Name: "getfsent", Header: "fstab.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "getfsspec", Header: "fstab.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "getfsfile", Header: "fstab.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "setfsent", Header: "fstab.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "endfsent", Header: "fstab.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "getttyent", Header: "ttyent.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "getttynam", Header: "ttyent.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "setttyent", Header: "ttyent.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "endttyent", Header: "ttyent.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altOldAlias},
	{Name: "dbm_fetch", Header: "ndbm.h", Keeps: KeepsResult, NullArg: Always, ReentrantAlternative: altDbm},
	{Name: "dbm_firstkey", Header: "ndbm.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altDbm},
	{Name: "dbm_nextkey", Header: "ndbm.h", Keeps: KeepsPlace, NullArg: Always, ReentrantAlternative: altDbm},
}

// LookupHiddenState returns the row of a function with hidden state.
func LookupHiddenState(name string) (HiddenState, bool) {
	for _, one := range HiddenStates {
		if one.Name == name {
			return one, true
		}
	}
	return HiddenState{}, false
}

// core is the row of what Tartarus offers in place of the function: the one in
// Replacements, else the column of its own.
func (h HiddenState) core() (Replacement, bool) {
	if r, ok := LookupReplacement(h.Name); ok {
		return r, true
	}
	if h.Core != nil {
		r := *h.Core
		r.Banned, r.RuleID = h.Name, NonreentrantRuleID
		return r, true
	}
	return Replacement{}, false
}

// Hint is what a finding tells the user to do. It is the only place where the
// words come together, so the lint and the documents cannot differ.
func (h HiddenState) Hint() string {
	r, ok := h.core()
	switch {
	case !ok:
		return h.ReentrantAlternative
	case r.Mechanism != "":
		return fmt.Sprintf("%s Mechanism: %s (docs/misra/mechanisms.md; example %s).", h.ReentrantAlternative, r.Mechanism, r.Example)
	default:
		return fmt.Sprintf("%s In Tartarus: %s (%s).", h.ReentrantAlternative, r.ReplacementSymbol, r.Header)
	}
}

// RenderHiddenStateHeader writes tools/tartarus-lint/src/hidden_state_gen.h.
func RenderHiddenStateHeader() string {
	var b strings.Builder
	b.WriteString("// Code generated from internal/diag/reentrant.go; DO NOT EDIT.\n")
	b.WriteString("// Regenerate with: TARTARUS_UPDATE_HIDDEN_STATE=1 go test ./internal/diag -run '^TestHiddenStateHeader$'\n")
	b.WriteString("// Included once, by checks_state.cpp, inside its namespace.\n")
	b.WriteString("const HiddenState kHiddenState[] = {\n")
	for _, h := range HiddenStates {
		fmt.Fprintf(&b, "    {%q, %q, Keeps::%s, %d, %q},\n", h.Name, h.Header, h.Keeps, h.NullArg, h.Hint())
	}
	b.WriteString("};\n")
	return b.String()
}
