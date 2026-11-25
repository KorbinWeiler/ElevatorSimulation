package algorithms_test

import (
	"testing"

	"elevator-sim/internal/algorithms"
	"elevator-sim/internal/models"
)

func TestBinarySearchAscending(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{Floor: 1},
		{Floor: 3},
		{Floor: 5},
		{Floor: 7},
	}

	if got := algorithms.BinarySearch(queue, 5); got != 2 {
		t.Fatalf("BinarySearch(queue, 5) = %d, want 2", got)
	}
	if got := algorithms.BinarySearch(queue, 6); got != -1 {
		t.Fatalf("BinarySearch(queue, 6) = %d, want -1", got)
	}
}

func TestBinarySearchDescending(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{Floor: 7},
		{Floor: 5},
		{Floor: 3},
		{Floor: 1},
	}

	if got := algorithms.BinarySearch(queue, 3); got != 2 {
		t.Fatalf("BinarySearch(queue, 3) = %d, want 2", got)
	}
	if got := algorithms.BinarySearch(queue, 6); got != -1 {
		t.Fatalf("BinarySearch(queue, 6) = %d, want -2", got)
	}
}

func TestBinarySearchAscendingOutOfBounds(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{Floor: 1},
		{Floor: 3},
		{Floor: 5},
		{Floor: 7},
	}

	if got := algorithms.BinarySearch(queue, 9); got != -1 {
		t.Fatalf("BinarySearch(queue, 9) = %d, want -1", got)
	}
}

func TestBinarySearchDescendingOutOfBounds(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{Floor: 7},
		{Floor: 5},
		{Floor: 3},
	}

	if got := algorithms.BinarySearch(queue, 1); got != -1 {
		t.Fatalf("BinarySearch(queue, 1) = %d, want -1", got)
	}
}
