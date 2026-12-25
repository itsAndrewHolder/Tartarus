/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_TOPO_H
#define T_TOPO_H

#include "tartarus.h"
#include "t_vec.h"

/*
 * Deterministic iterative Kahn topological sorter over caller-supplied
 * backing arrays (CP 7.22; Q22: explicit worklist, zero recursion, zero exit).
 *
 * Node IDs are arbitrary t_u32 values mapped to dense insertion indices via
 * open addressing hashed with t_map_u32_hash. Edges are stored in dense
 * (from, to) arrays indexed by an intrusive forward-star list. Ties among
 * ready nodes (indegree zero) are broken strictly by t_topo_add_node insertion
 * order using a binary min-heap ready worklist, never by hash order or edge
 * insertion order.
 *
 * Callers with string node keys may map strings to t_u32 IDs through t_map.
 * Small graphs (up to T_VEC_PAGES * T_VEC_PER_PAGE nodes) may also emit their
 * sorted order directly into a t_vec_t via t_topo_sort_vec.
 */

/* Status codes returned by t_topo operations. */
typedef enum t_topo_status_e {
    T_TOPO_OK = 0,
    T_TOPO_CYCLE = 1,
    T_TOPO_FULL = 2,
    T_TOPO_UNKNOWN_NODE = 3,
    T_TOPO_ERR_ARG = 4
} t_topo_status_t;

/* Capacity ceilings (16-bit signed-int safe for strict C89 enums). */
enum {
    T_TOPO_MAX_NODES_LIMIT = 16384,
    T_TOPO_MAX_EDGES_LIMIT = 32767
};

/*
 * Caller-supplied disjoint backing arrays for a graph of (max_nodes,
 * max_edges). Required lengths (caller-enforced preconditions, not runtime-
 * checkable in C89):
 *   node_ids, head, indeg, work_indeg, ready: max_nodes
 *   id_slots: t_topo_slot_cap(max_nodes)
 *   edge_from, edge_to, edge_next: max_edges (may be NULL only when max_edges == 0)
 * The caller must keep all arrays alive and disjoint for the lifetime of g.
 */
typedef struct t_topo_buf_s {
    t_u32 *node_ids;
    t_u32 *id_slots;
    t_u32 *head;
    t_u32 *indeg;
    t_u32 *work_indeg;
    t_u32 *ready;
    t_u32 *edge_from;
    t_u32 *edge_to;
    t_u32 *edge_next;
} t_topo_buf_t;

/* Caller-owned graph state. Treat all fields as private. */
typedef struct t_topo_s {
    t_topo_buf_t buf;
    t_u32 max_nodes;
    t_u32 max_edges;
    t_u32 slot_cap;
    t_u32 heap_depth;
    t_u32 node_count;
    t_u32 edge_count;
} t_topo_t;

/*
 * Return the required length of id_slots for max_nodes
 * (1..T_TOPO_MAX_NODES_LIMIT): the smallest power of two >= 2 * max_nodes.
 * Returns 0 when max_nodes is out of range.
 */
t_u32 t_topo_slot_cap(t_u32 max_nodes);

/*
 * Initialize an empty graph g over the caller-supplied disjoint arrays in buf.
 * Returns T_TOPO_ERR_ARG when g or buf is NULL, any required array pointer is
 * NULL, or limits are out of range. Nothing in *g is modified on error.
 */
t_topo_status_t t_topo_init(t_topo_t *g, const t_topo_buf_t *buf,
                            t_u32 max_nodes, t_u32 max_edges);

/*
 * Register node id in insertion order. Adding an already-present id is
 * idempotent (returns T_TOPO_OK without changing insertion order or count).
 * Returns T_TOPO_FULL when node_count == max_nodes for a new id, or
 * T_TOPO_ERR_ARG when g is not initialized.
 */
t_topo_status_t t_topo_add_node(t_topo_t *g, t_u32 id);

/*
 * Add directed edge from -> to (parallel edges and self-loops are recorded).
 * Returns T_TOPO_UNKNOWN_NODE if either endpoint has not been added,
 * T_TOPO_FULL if edge_count == max_edges, or T_TOPO_ERR_ARG if g is invalid.
 */
t_topo_status_t t_topo_add_edge(t_topo_t *g, t_u32 from, t_u32 to);

/*
 * Compute a deterministic topological order of g into out_ids[0 .. out_cap-1]
 * and write the emitted count to *out_len. Non-destructive: g may be sorted
 * repeatedly. Returns T_TOPO_FULL (and sets *out_len = 0) if out_cap <
 * node_count; T_TOPO_CYCLE (sets *out_len = 0 and, if cycle_node != NULL,
 * writes the id of a node lying on a directed cycle) if a cycle exists; or
 * T_TOPO_ERR_ARG on invalid arguments.
 */
t_topo_status_t t_topo_sort(t_topo_t *g, t_u32 *out_ids, t_u32 out_cap,
                            t_u32 *out_len, t_u32 *cycle_node);

/*
 * Compute a deterministic topological order of g into an initialized t_vec_t
 * out_vec (cleared first). Returns T_TOPO_FULL without altering out_vec if
 * t_vec_cap(out_vec) < node_count; T_TOPO_CYCLE (leaving out_vec empty and
 * writing a cycle member to *cycle_node when non-NULL) if a cycle exists; or
 * T_TOPO_ERR_ARG on invalid arguments, when the epoch of its space ends or
 * when a page of out_vec cannot be pinned: out_vec then holds what it held,
 * nothing, or the first ids that the sort gave, and *cycle_node may be written.
 */
t_topo_status_t t_topo_sort_vec(t_topo_t *g, t_vec_t *out_vec,
                                t_u32 *cycle_node);

/* Return the number of registered nodes in g, or 0 if g is not initialized. */
t_u32 t_topo_node_count(const t_topo_t *g);

/* Return the number of registered edges in g, or 0 if g is not initialized. */
t_u32 t_topo_edge_count(const t_topo_t *g);

#endif
