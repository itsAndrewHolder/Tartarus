cmake_minimum_required(VERSION 3.20)
project(tartarus-lint LANGUAGES C CXX ASM)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

find_package(LLVM REQUIRED CONFIG)
find_package(Clang REQUIRED CONFIG)

message(STATUS "Found LLVM ${LLVM_PACKAGE_VERSION}")
message(STATUS "Using LLVMConfig.cmake in: ${LLVM_DIR}")
message(STATUS "Using ClangConfig.cmake in: ${Clang_DIR}")

# Dogfooded C89 lexical scanner / classifier built cleanly as strict ISO C89
add_library(t_cscan_c89 STATIC
    ../../core/t_cscan/t_cscan_lex.c
    ../../core/t_cscan/t_cscan_classify.c
    ../../core/t_rtmath/t_rtmath.c
    ../../include/tartarus_runtime.c
    # CP 3.5: the runtime's assert printer and its isolated assembly.
    ../../include/tartarus_rt_assert.c
    # CP 8.21b: t_rt_write and t_rt_trap live in the CPU's one file.
    ../../arch/linux/t_os_sys.x86_64.S
)
set_target_properties(t_cscan_c89 PROPERTIES
    C_STANDARD 90
    C_STANDARD_REQUIRED ON
    C_EXTENSIONS OFF
)
target_include_directories(t_cscan_c89 PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/../../include
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_cscan
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_rtmath
)
target_compile_options(t_cscan_c89 PRIVATE
    -std=c89
    -pedantic-errors
    -Wall
    -Wextra
    -Werror
)

# Dogfooded clean-room C89 JSON tokenizer & RFC 8259 string escaper
add_library(t_json_c89 STATIC
    ../../core/t_json/t_json.c
)
set_target_properties(t_json_c89 PROPERTIES
    C_STANDARD 90
    C_STANDARD_REQUIRED ON
    C_EXTENSIONS OFF
)
target_include_directories(t_json_c89 PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/../../include
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_json
)
target_compile_options(t_json_c89 PRIVATE
    -std=c89
    -pedantic-errors
    -Wall
    -Wextra
    -Werror
)

# Dogfooded C89 line, provenance, preprocessor, safety-comment & doc hygiene scanner
add_library(t_pcheck_c89 STATIC
    ../../core/t_pcheck/t_pcheck.c
)
set_target_properties(t_pcheck_c89 PROPERTIES
    C_STANDARD 90
    C_STANDARD_REQUIRED ON
    C_EXTENSIONS OFF
)
target_include_directories(t_pcheck_c89 PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/../../include
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_pcheck
)
target_compile_options(t_pcheck_c89 PRIVATE
    -std=c89
    -pedantic-errors
    -Wall
    -Wextra
    -Werror
)

add_executable(tartarus-lint
    src/main.cpp
    src/json_out.cpp
    src/checks_pp.cpp
    src/source_text.cpp
    src/checks_ast.cpp
    src/concurrency.cpp
    src/checks_threads.cpp
    src/checks_atomics.cpp
    src/checks_misra25.cpp
    src/resources.cpp
    src/checks_padding.cpp
    src/checks_state.cpp
    src/ways.cpp
    src/values.cpp
    src/checks_divmin.cpp
    src/stackgraph.cpp
    src/exports.cpp
)

option(TARTARUS_LINT_SELFTEST "Compile in MISRA 2025 harness selftest rules (CP 8.1)" ON)

target_include_directories(tartarus-lint SYSTEM PRIVATE
    ${LLVM_INCLUDE_DIRS}
    ${CLANG_INCLUDE_DIRS}
)
target_include_directories(tartarus-lint PRIVATE
    ${CMAKE_CURRENT_SOURCE_DIR}/src
    ${CMAKE_CURRENT_SOURCE_DIR}/../../include
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_cscan
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_json
    ${CMAKE_CURRENT_SOURCE_DIR}/../../core/t_pcheck
)

separate_arguments(LLVM_DEFINITIONS_LIST NATIVE_COMMAND ${LLVM_DEFINITIONS})
target_compile_definitions(tartarus-lint PRIVATE ${LLVM_DEFINITIONS_LIST})
if(TARTARUS_LINT_SELFTEST)
    target_compile_definitions(tartarus-lint PRIVATE TARTARUS_LINT_SELFTEST=1)
endif()

target_compile_options(tartarus-lint PRIVATE
    -Wall
    -Wextra
    -Werror
    -fno-rtti
)

target_link_libraries(tartarus-lint PRIVATE
    t_json_c89
    t_pcheck_c89
    t_cscan_c89
    clang-cpp
    LLVM
)
