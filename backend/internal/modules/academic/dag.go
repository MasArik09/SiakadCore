package academic

import (
	"errors"

	"github.com/google/uuid"
)

var (
	ErrSelfPrerequisite   = errors.New("a course cannot be a prerequisite of itself")
	ErrCyclicPrerequisite = errors.New("circular dependency detected in prerequisite graph")
)

// Edge represents a directed prerequisite dependency: PrerequisiteID -> CourseID
// (a student must complete PrerequisiteID before taking CourseID).
type Edge struct {
	PrerequisiteID uuid.UUID
	CourseID       uuid.UUID
}

// ValidateDAG runs Kahn's topological sort algorithm over nodes and edges (plus candidate).
// It returns ErrCyclicPrerequisite if a cycle exists (e.g. A -> B -> C -> A), or the
// topological ordering when valid.
func ValidateDAG(nodes []uuid.UUID, existing []Edge, candidate Edge) ([]uuid.UUID, error) {
	if candidate.PrerequisiteID == candidate.CourseID {
		return nil, ErrSelfPrerequisite
	}

	nodeSet := make(map[uuid.UUID]struct{}, len(nodes)+2)
	for _, n := range nodes {
		nodeSet[n] = struct{}{}
	}
	nodeSet[candidate.PrerequisiteID] = struct{}{}
	nodeSet[candidate.CourseID] = struct{}{}

	inDegree := make(map[uuid.UUID]int, len(nodeSet))
	adj := make(map[uuid.UUID][]uuid.UUID, len(nodeSet))
	seenEdges := make(map[[2]uuid.UUID]struct{}, len(existing)+1)

	addEdge := func(e Edge) error {
		if e.PrerequisiteID == e.CourseID {
			return ErrSelfPrerequisite
		}
		key := [2]uuid.UUID{e.PrerequisiteID, e.CourseID}
		if _, dup := seenEdges[key]; dup {
			return nil
		}
		seenEdges[key] = struct{}{}
		if _, ok := nodeSet[e.PrerequisiteID]; !ok {
			nodeSet[e.PrerequisiteID] = struct{}{}
		}
		if _, ok := nodeSet[e.CourseID]; !ok {
			nodeSet[e.CourseID] = struct{}{}
		}
		adj[e.PrerequisiteID] = append(adj[e.PrerequisiteID], e.CourseID)
		inDegree[e.CourseID]++
		return nil
	}

	for _, e := range existing {
		if err := addEdge(e); err != nil {
			return nil, err
		}
	}
	if err := addEdge(candidate); err != nil {
		return nil, err
	}

	queue := make([]uuid.UUID, 0, len(nodeSet))
	for id := range nodeSet {
		if inDegree[id] == 0 {
			queue = append(queue, id)
		}
	}

	order := make([]uuid.UUID, 0, len(nodeSet))
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		order = append(order, curr)

		for _, next := range adj[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}

	if len(order) != len(nodeSet) {
		return nil, ErrCyclicPrerequisite
	}
	return order, nil
}
