package algorithms

import "elevator-sim/internal/models"

func BinarySearch(queue []models.ElevatorInstruction, newFloor int) int {
	left := 0
	right := len(queue) - 1

	if len(queue) == 0 {
		return -1
	}

	ascending := queue[left].Floor <= queue[right].Floor

	for left <= right {
		mid := left + (right-left)/2
		currentFloor := queue[mid].Floor

		if currentFloor == newFloor {
			return mid
		}

		if ascending {
			if currentFloor < newFloor {
				left = mid + 1
			} else {
				right = mid - 1
			}
		} else {
			if currentFloor > newFloor {
				left = mid + 1
			} else {
				right = mid - 1
			}
		}
	}
	return -1
}

// Why is this not built in?
func Abs(val int) int {
	if val < 0 {
		return -val
	}
	return val
}