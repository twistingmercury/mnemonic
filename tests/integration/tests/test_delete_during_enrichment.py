"""Deleting a pattern while the enricher is working on it leaves nothing in the graph.

These need the running compose stack. The stub holds each OpenAI call, so the
delete lands while the enricher is extracting concepts: after it has loaded the
pattern and before it writes the graph. A neighbour that shares a concept with
the deleted pattern must come through untouched.
"""

import time

from conftest import CreatePattern

from mnemonic_e2e import wait
from mnemonic_e2e.api import ApiClient
from mnemonic_e2e.db import Graph, Pg
from mnemonic_e2e.stub import StubClient

HOLD_MS = 5000
# Long enough for the held extraction call and the graph write after it.
SETTLE_S = HOLD_MS / 1000 + 3


def test_delete_during_concept_extraction_leaves_no_graph_node(
    api: ApiClient, pg: Pg, graph: Graph, injected_failures: StubClient, create_pattern: CreatePattern
) -> None:
    token = wait.unique_name("orphan")
    # The shared concept must not contain the token, or the stub would hold the neighbour too.
    shared = wait.unique_name("kept")
    neighbour = create_pattern(f"integ-{shared}", f"## Overview\n\nNeighbour.\n\nConcepts: {shared}\n")
    wait.enriched(api, neighbour.id)
    injected_failures.delay(match=token, ms=HOLD_MS)
    content = f"## Overview\n\n{token}\n\nConcepts: {token}-concept, {shared}\n"
    pattern = create_pattern(f"integ-{token}", content)

    # An enriched chunk means the embedding is done and the extraction call is next.
    wait.until(
        lambda: [chunk.enrichment_status for chunk in pg.chunks_for_pattern(pattern.id)],
        f"the chunk of {pattern.id} to be embedded",
        done=lambda statuses: statuses == ["enriched"],
    )
    assert graph.pattern_count(pattern.id) == 0, "the graph was written before the delete; the hold did not work"
    deleted = api.delete(pattern.id)
    assert deleted.status == 204, f"delete: status {deleted.status}\nbody: {deleted.text}"

    time.sleep(SETTLE_S)

    assert graph.pattern_count(pattern.id) == 0, "the deleted pattern is back in the graph"
    assert graph.concepts_with_prefix(token) == [], "the deleted pattern left its concepts in the graph"
    assert graph.related_pattern_ids(neighbour.id) == [], "the neighbour is still related to the deleted pattern"
    assert graph.concepts_of(neighbour.id) == [shared], "the cleanup dropped a concept another pattern mentions"
