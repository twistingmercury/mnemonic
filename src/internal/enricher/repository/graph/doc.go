// Package graph writes enriched patterns into the Neo4j knowledge graph: the
// Pattern node, its MENTIONED_IN concepts, and RELATED_TO edges to patterns
// that share concepts. It also removes the node of a pattern deleted during
// enrichment.
package graph
