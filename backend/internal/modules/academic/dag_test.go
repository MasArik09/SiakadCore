package academic

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestValidateDAG(t *testing.T) {
	a := uuid.New()
	b := uuid.New()
	c := uuid.New()
	d := uuid.New()
	e := uuid.New()

	t.Run("valid linear chain A -> B -> C", func(t *testing.T) {
		existing := []Edge{{PrerequisiteID: a, CourseID: b}}
		order, err := ValidateDAG([]uuid.UUID{a, b, c}, existing, Edge{PrerequisiteID: b, CourseID: c})
		if err != nil {
			t.Fatalf("expected valid DAG, got error: %v", err)
		}
		if len(order) != 3 {
			t.Fatalf("expected 3 nodes in topological order, got %d", len(order))
		}
		pos := map[uuid.UUID]int{}
		for i, id := range order {
			pos[id] = i
		}
		if !(pos[a] < pos[b] && pos[b] < pos[c]) {
			t.Fatalf("invalid topological order: %v", order)
		}
	})

	t.Run("valid diamond DAG A -> B, A -> C, B -> D, C -> D", func(t *testing.T) {
		existing := []Edge{
			{PrerequisiteID: a, CourseID: b},
			{PrerequisiteID: a, CourseID: c},
			{PrerequisiteID: b, CourseID: d},
		}
		order, err := ValidateDAG([]uuid.UUID{a, b, c, d}, existing, Edge{PrerequisiteID: c, CourseID: d})
		if err != nil {
			t.Fatalf("expected valid diamond DAG, got error: %v", err)
		}
		if len(order) != 4 {
			t.Fatalf("expected 4 nodes, got %d", len(order))
		}
	})

	t.Run("reject self loop A -> A", func(t *testing.T) {
		_, err := ValidateDAG([]uuid.UUID{a}, nil, Edge{PrerequisiteID: a, CourseID: a})
		if !errors.Is(err, ErrSelfPrerequisite) {
			t.Fatalf("expected ErrSelfPrerequisite, got %v", err)
		}
	})

	t.Run("reject 2-node cycle A -> B -> A", func(t *testing.T) {
		existing := []Edge{{PrerequisiteID: a, CourseID: b}}
		_, err := ValidateDAG([]uuid.UUID{a, b}, existing, Edge{PrerequisiteID: b, CourseID: a})
		if !errors.Is(err, ErrCyclicPrerequisite) {
			t.Fatalf("expected ErrCyclicPrerequisite, got %v", err)
		}
	})

	t.Run("reject 3-node cycle A -> B -> C -> A", func(t *testing.T) {
		existing := []Edge{
			{PrerequisiteID: a, CourseID: b},
			{PrerequisiteID: b, CourseID: c},
		}
		_, err := ValidateDAG([]uuid.UUID{a, b, c, d}, existing, Edge{PrerequisiteID: c, CourseID: a})
		if !errors.Is(err, ErrCyclicPrerequisite) {
			t.Fatalf("expected ErrCyclicPrerequisite, got %v", err)
		}
	})

	t.Run("reject cycle inside disconnected component", func(t *testing.T) {
		existing := []Edge{
			{PrerequisiteID: a, CourseID: b}, // acyclic component
			{PrerequisiteID: c, CourseID: d},
			{PrerequisiteID: d, CourseID: e},
		}
		_, err := ValidateDAG([]uuid.UUID{a, b, c, d, e}, existing, Edge{PrerequisiteID: e, CourseID: c})
		if !errors.Is(err, ErrCyclicPrerequisite) {
			t.Fatalf("expected ErrCyclicPrerequisite, got %v", err)
		}
	})

	t.Run("duplicate existing edge does not trigger false cycle", func(t *testing.T) {
		existing := []Edge{{PrerequisiteID: a, CourseID: b}}
		_, err := ValidateDAG([]uuid.UUID{a, b}, existing, Edge{PrerequisiteID: a, CourseID: b})
		if err != nil {
			t.Fatalf("expected duplicate edge to remain acyclic, got %v", err)
		}
	})
}
